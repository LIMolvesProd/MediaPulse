<?php

declare(strict_types=1);

namespace Tests\Feature\Reporting;

use App\Models\User;
use App\Modules\Identity\Domain\Workspace;
use App\Modules\Ingestion\Infrastructure\SyncMentions;
use App\Modules\Messaging\Application\RunPlatformJob;
use App\Modules\Reporting\Application\GenerateReportJob;
use App\Modules\Reporting\Application\ReportExports;
use Illuminate\Filesystem\FilesystemAdapter;
use Illuminate\Foundation\Testing\RefreshDatabase;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\Queue;
use Illuminate\Support\Facades\Storage;
use Illuminate\Support\Str;
use Mockery;
use RuntimeException;
use Tests\TestCase;

final class WorkspaceReportsTest extends TestCase
{
    use RefreshDatabase;

    public function test_a_member_can_queue_a_report_and_download_both_files_when_ready(): void
    {
        $user = User::factory()->create();
        $workspace = Workspace::create(['name' => 'Newsroom']);
        $workspace->members()->attach($user);
        DB::table('mentions')->insert([
            'workspace_id' => $workspace->id,
            'source_key' => 'paged',
            'external_id' => 'post-42',
            'version' => 1,
            'published_at' => '2026-11-24 09:00:00+00:00',
            'text' => 'Example publication',
        ]);
        Storage::fake('reports');
        Queue::fake();
        $url = "/workspaces/{$workspace->id}/reports";

        $this->actingAs($user)->post($url)->assertRedirect($url);

        $id = (string) DB::table('report_snapshots')->where('workspace_id', $workspace->id)->value('id');
        $this->assertDatabaseHas('report_snapshots', ['id' => $id, 'status' => 'queued']);
        $outboxId = (string) DB::table('job_outbox')->where('report_id', $id)->value('id');
        $this->artisan('jobs:publish-outbox', ['--once' => true])->assertSuccessful();
        Queue::assertPushed(RunPlatformJob::class, static fn (RunPlatformJob $job): bool => $job->outboxId === $outboxId);
        $this->get($url)->assertOk()->assertSee('В очереди')->assertDontSee("{$id}/csv");
        $this->get("{$url}/{$id}/csv")->assertConflict();

        (new RunPlatformJob($outboxId))->handle(app(ReportExports::class), app(SyncMentions::class));

        $this->assertDatabaseHas('report_snapshots', ['id' => $id, 'status' => 'ready']);
        $this->get($url)->assertOk()->assertSee('Готов')->assertSee("{$id}/csv");
        $this->get("{$url}/{$id}/html")->assertDownload("report-{$id}.html");
        $csv = $this->get("{$url}/{$id}/csv")->assertDownload("report-{$id}.csv");
        self::assertStringContainsString("paged,1\n", $csv->streamedContent());
    }

    public function test_report_downloads_use_membership_and_the_workspace_in_the_url(): void
    {
        $member = User::factory()->create();
        $workspace = Workspace::create(['name' => 'Newsroom']);
        $other = Workspace::create(['name' => 'Private']);
        $workspace->members()->attach($member);
        $id = $this->legacyReport($other->id);

        $this->get("/workspaces/{$other->id}/reports/{$id}/csv")->assertRedirect('/login');
        $this->actingAs($member)->get("/workspaces/{$other->id}/reports/{$id}/csv")->assertForbidden();
        $this->get("/workspaces/{$workspace->id}/reports/{$id}/csv")->assertNotFound();
        Queue::fake();
        $this->post("/workspaces/{$other->id}/reports")->assertForbidden();
        Queue::assertNothingPushed();
        $this->assertDatabaseCount('job_outbox', 0);
    }

    public function test_a_member_can_select_the_daily_report_from_the_reports_page(): void
    {
        $user = User::factory()->create();
        $workspace = Workspace::create(['name' => 'Newsroom']);
        $workspace->members()->attach($user);
        $url = "/workspaces/{$workspace->id}/reports";

        $this->actingAs($user)->postJson($url, ['period' => 'week'])
            ->assertUnprocessable()->assertJsonValidationErrors('period');
        $this->assertDatabaseCount('report_snapshots', 0);

        $this->post($url, ['period' => 'daily'])->assertRedirect($url);
        $day = now('UTC')->toDateString();
        $this->assertDatabaseHas('report_snapshots', ['workspace_id' => $workspace->id, 'report_day' => $day]);
        $this->get($url)->assertOk()->assertSee($day.' (UTC)');
    }

    public function test_a_member_can_select_a_date_range_and_both_dates_are_included(): void
    {
        $user = User::factory()->create();
        $workspace = Workspace::create(['name' => 'Newsroom']);
        $workspace->members()->attach($user);
        $url = "/workspaces/{$workspace->id}/reports";
        $this->actingAs($user)->postJson($url, ['period' => 'range', 'from' => '2026-12-11', 'to' => '2026-12-10'])
            ->assertUnprocessable()->assertJsonValidationErrors('to');
        $this->assertDatabaseCount('report_snapshots', 0);

        foreach (['2026-10-31 23:59:59.999999+00', '2026-11-01 00:00:00.000000+00', '2026-12-10 23:59:59.999999+00', '2026-12-11 00:00:00.000000+00'] as $i => $date) {
            DB::table('mentions')->insert([
                'workspace_id' => $workspace->id,
                'source_key' => 'paged',
                'external_id' => "range-{$i}",
                'version' => 1,
                'published_at' => $date,
                'text' => 'Boundary publication',
            ]);
        }

        Storage::fake('reports');
        Queue::fake();
        $this->post($url, ['period' => 'range', 'from' => '2026-11-01', 'to' => '2026-12-10'])->assertRedirect($url);
        $this->post($url, ['period' => 'range', 'from' => '2026-11-01', 'to' => '2026-11-01'])->assertRedirect($url);
        $ids = DB::table('job_outbox')->join('report_snapshots', 'job_outbox.report_id', '=', 'report_snapshots.id')
            ->pluck('job_outbox.id', 'report_snapshots.report_end_day');
        $this->artisan('jobs:publish-outbox', ['--once' => true])->assertSuccessful();
        Queue::assertPushedOn('platform.heavy', RunPlatformJob::class, static fn (RunPlatformJob $job): bool => $job->outboxId === $ids['2026-12-10']);
        Queue::assertPushedOn('platform.light', RunPlatformJob::class, static fn (RunPlatformJob $job): bool => $job->outboxId === $ids['2026-11-01']);

        foreach ($ids as $id) {
            (new RunPlatformJob($id))->handle(app(ReportExports::class), app(SyncMentions::class));
        }

        $summaries = DB::table('report_snapshots')->pluck('summary', 'report_end_day');
        self::assertSame(2, json_decode($summaries['2026-12-10'], true, flags: JSON_THROW_ON_ERROR)['total_mentions']);
        self::assertSame(1, json_decode($summaries['2026-11-01'], true, flags: JSON_THROW_ON_ERROR)['total_mentions']);
        $this->get($url)->assertOk()->assertSee('2026-11-01 — 2026-12-10 (UTC)');
    }

    public function test_a_preexisting_summary_can_be_downloaded_and_its_source_is_escaped(): void
    {
        $member = User::factory()->create();
        $workspace = Workspace::create(['name' => 'Newsroom']);
        $workspace->members()->attach($member);
        $id = $this->legacyReport($workspace->id);
        $url = "/workspaces/{$workspace->id}/reports/{$id}";

        $html = $this->actingAs($member)->get("{$url}/html")->assertDownload("report-{$id}.html")->streamedContent();
        self::assertStringContainsString('&lt;script&gt;', $html);
        self::assertStringNotContainsString('<script>', $html);
        $csv = $this->get("{$url}/csv")->assertDownload("report-{$id}.csv")->streamedContent();
        self::assertStringContainsString("'=2+2,1", $csv);
    }

    public function test_a_failed_export_stays_unpublished_and_can_be_marked_failed(): void
    {
        $workspace = Workspace::create(['name' => 'Newsroom']);
        $id = Str::uuid()->toString();
        $disk = Mockery::mock(FilesystemAdapter::class);
        Storage::shouldReceive('disk')->with('reports')->andReturn($disk);
        $disk->shouldReceive('put')->once()->andReturnUsing(function () use ($id): bool {
            $this->assertDatabaseHas('report_snapshots', ['id' => $id, 'status' => 'running', 'export_key' => null]);

            return true;
        });
        $disk->shouldReceive('put')->once()->andReturn(false);
        $disk->shouldReceive('deleteDirectory')->once()->andReturn(true);
        $job = new GenerateReportJob($id, $workspace->id);

        try {
            $job->handle(app(ReportExports::class));
            self::fail('The failed file write should throw.');
        } catch (RuntimeException $error) {
            $job->failed($error);
        }

        $this->assertDatabaseHas('report_snapshots', ['id' => $id, 'status' => 'failed', 'export_key' => null]);
    }

    private function legacyReport(int $workspace): string
    {
        $id = Str::uuid()->toString();
        DB::table('report_snapshots')->insert([
            'id' => $id,
            'workspace_id' => $workspace,
            'summary' => json_encode(['total_mentions' => 2, 'by_source' => ['<script>' => 1, '=2+2' => 1]], JSON_THROW_ON_ERROR),
        ]);

        return $id;
    }
}
