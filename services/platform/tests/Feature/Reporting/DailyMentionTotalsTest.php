<?php

declare(strict_types=1);

namespace Tests\Feature\Reporting;

use App\Modules\Identity\Domain\Workspace;
use App\Modules\Ingestion\Domain\Mention;
use App\Modules\Ingestion\Infrastructure\DatabaseMentionStore;
use App\Modules\Reporting\Application\DailyMentionTotals;
use App\Modules\Reporting\Application\GenerateReportJob;
use App\Modules\Reporting\Application\ReportExports;
use Illuminate\Foundation\Testing\RefreshDatabase;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\Storage;
use Illuminate\Support\Str;
use Tests\TestCase;

final class DailyMentionTotalsTest extends TestCase
{
    use RefreshDatabase;

    public function test_a_report_uses_completed_totals_and_reads_unfinished_days_from_mentions(): void
    {
        $this->travelTo(now('UTC')->setDate(2026, 12, 15)->setTime(12, 0));
        $workspace = Workspace::create(['name' => 'Reports']);
        $other = Workspace::create(['name' => 'Other']);
        $store = app(DatabaseMentionStore::class);
        $store->saveBatch([
            new Mention($workspace->id, 'paged', 'old', 1, '2026-09-15T10:00:00Z', 'Old'),
            new Mention($workspace->id, 'paged', 'completed', 1, '2026-12-13T10:00:00Z', 'Completed'),
            new Mention($workspace->id, 'cursor', 'move', 1, '2026-12-13T11:00:00Z', 'Move'),
            new Mention($workspace->id, 'paged', 'today', 1, '2026-12-15T10:00:00Z', 'Today'),
        ]);
        $store->saveBatch([new Mention($other->id, 'paged', 'private', 1, '2026-12-13T10:00:00Z', 'Private')]);
        $this->artisan('reports:refresh-daily-totals')->assertSuccessful();
        $this->assertDatabaseHas('mention_daily_totals', [
            'workspace_id' => $workspace->id, 'day' => '2026-12-13', 'revision' => 1, 'built_revision' => 1,
        ]);
        $this->assertDatabaseHas('mention_daily_totals', [
            'workspace_id' => $workspace->id, 'day' => '2026-12-15', 'built_revision' => null,
        ]);

        $store->saveBatch([
            new Mention($workspace->id, 'cursor', 'late', 1, '2026-12-13T15:00:00Z', 'Late'),
            new Mention($workspace->id, 'cursor', 'move', 2, '2026-12-14T11:00:00Z', 'Move'),
        ]);
        $this->assertSame(['cursor' => 2, 'paged' => 2], $this->report($workspace->id, '2026-12-13', '2026-12-15'));
        $this->assertSame(['cursor' => 2, 'paged' => 3], $this->report($workspace->id));
        $this->artisan('reports:refresh-daily-totals')->assertSuccessful();
        $this->assertSame(['cursor' => 2, 'paged' => 2], $this->report($workspace->id, '2026-12-13', '2026-12-15'));
        $this->assertSame(['paged' => 1], $this->report($workspace->id, '2026-12-15', null));

        $this->assertDatabaseHas('mention_daily_totals', [
            'workspace_id' => $workspace->id, 'day' => '2026-12-14', 'revision' => 2, 'built_revision' => 2,
        ]);
    }

    public function test_an_old_rebuild_cannot_publish_after_a_new_post_arrives(): void
    {
        $this->travelTo(now('UTC')->setDate(2026, 12, 15)->setTime(12, 0));
        $workspace = Workspace::create(['name' => 'Reports']);
        $store = app(DatabaseMentionStore::class);
        $store->saveBatch([new Mention($workspace->id, 'paged', 'first', 1, '2026-12-14T10:00:00Z', 'First')]);
        $day = DB::table('mention_daily_totals')->where('workspace_id', $workspace->id)->first();
        $store->saveBatch([new Mention($workspace->id, 'paged', 'second', 1, '2026-12-14T11:00:00Z', 'Second')]);

        $totals = app(DailyMentionTotals::class);
        self::assertFalse($totals->publish($workspace->id, '2026-12-14', (int) $day->revision, ['paged' => 1]));
        $this->assertDatabaseHas('mention_daily_totals', [
            'workspace_id' => $workspace->id, 'day' => '2026-12-14', 'revision' => 2, 'built_revision' => null,
        ]);
        self::assertTrue($totals->publish($workspace->id, '2026-12-14', 2, ['paged' => 2]));
        self::assertFalse($totals->publish($workspace->id, '2026-12-14', 2, ['paged' => 2]));
    }

    public function test_the_window_drops_old_totals_and_keeps_the_underlying_history(): void
    {
        $this->travelTo(now('UTC')->setDate(2026, 12, 15)->setTime(12, 0));
        $workspace = Workspace::create(['name' => 'Reports']);
        $store = app(DatabaseMentionStore::class);
        $store->saveBatch([
            new Mention($workspace->id, 'paged', 'oldest', 1, '2026-09-16T10:00:00Z', 'Oldest'),
            new Mention($workspace->id, 'paged', 'today', 1, '2026-12-15T10:00:00Z', 'Today'),
        ]);
        self::assertTrue(app(DailyMentionTotals::class)->publish($workspace->id, '2026-09-16', 1, ['paged' => 1]));

        $this->travelTo(now('UTC')->setDate(2026, 12, 16)->setTime(0, 0));
        $this->artisan('reports:refresh-daily-totals')->assertSuccessful();

        $this->assertDatabaseMissing('mention_daily_totals', ['workspace_id' => $workspace->id, 'day' => '2026-09-16']);
        $this->assertDatabaseHas('mention_daily_totals', [
            'workspace_id' => $workspace->id, 'day' => '2026-12-15', 'built_revision' => 1,
        ]);
        $this->assertSame(['paged' => 2], $this->report($workspace->id));
    }

    /** @return array<string, int> */
    private function report(int $workspaceId, ?string $firstDay = null, ?string $lastDay = null): array
    {
        Storage::fake('reports');
        $id = Str::uuid()->toString();
        DB::table('report_snapshots')->insert([
            'id' => $id,
            'workspace_id' => $workspaceId,
            'status' => 'queued',
            'report_day' => $firstDay,
            'report_end_day' => $lastDay,
        ]);
        (new GenerateReportJob($id, $workspaceId))->handle(app(ReportExports::class));
        $row = DB::table('report_snapshots')->where('id', $id)->first();
        self::assertSame('ready', $row->status);

        return json_decode($row->summary, true, flags: JSON_THROW_ON_ERROR)['by_source'];
    }
}
