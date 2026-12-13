<?php

declare(strict_types=1);

namespace Tests\Feature\Messaging;

use App\Modules\Ingestion\Infrastructure\SyncMentions;
use App\Modules\Messaging\Application\RunPlatformJob;
use App\Modules\Reporting\Application\GenerateReportJob;
use App\Modules\Reporting\Application\ReportExports;
use Illuminate\Foundation\Testing\RefreshDatabase;
use Illuminate\Support\Carbon;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\Http;
use Illuminate\Support\Facades\Queue;
use Illuminate\Support\Facades\Storage;
use Illuminate\Support\Str;
use Tests\TestCase;

final class PlatformJobsTest extends TestCase
{
    use RefreshDatabase;

    public function test_the_commands_publish_sync_and_reports_to_dedicated_rabbitmq_queues(): void
    {
        $workspace = DB::table('workspaces')->insertGetId(['name' => 'Newsroom']);
        config(['ingestion.simulator_url' => 'http://simulator']);
        config(['queue.connections.rabbitmq.queue' => 'workspace-jobs']);
        Queue::fake();
        Http::fake();

        $this->artisan('mentions:sync', ['workspace' => $workspace, 'source' => 'paged'])->assertSuccessful();
        $this->artisan('reports:generate', ['workspace' => $workspace])->assertSuccessful();
        $this->artisan('reports:generate', ['workspace' => $workspace, '--period' => 'daily'])->assertSuccessful();

        Queue::assertNothingPushed();
        $this->assertDatabaseHas('job_outbox', ['kind' => 'sync', 'workspace_id' => $workspace, 'source_key' => 'paged']);
        $this->assertDatabaseHas('job_outbox', ['kind' => 'report', 'workspace_id' => $workspace]);
        $this->artisan('jobs:publish-outbox', ['--once' => true])->assertSuccessful();
        Queue::assertPushed(RunPlatformJob::class, 3);
        $syncId = DB::table('job_outbox')->where('kind', 'sync')->value('id');
        $dailyId = DB::table('job_outbox')->whereIn('report_id', DB::table('report_snapshots')->select('id')->whereNotNull('report_day'))->value('id');
        $allId = DB::table('job_outbox')->whereIn('report_id', DB::table('report_snapshots')->select('id')->whereNull('report_day'))->value('id');
        Queue::assertPushedOn('workspace-jobs.reliable', RunPlatformJob::class, static fn (RunPlatformJob $job): bool => $job->outboxId === $syncId);
        Queue::assertPushedOn('workspace-jobs.light', RunPlatformJob::class, static fn (RunPlatformJob $job): bool => $job->outboxId === $dailyId);
        Queue::assertPushedOn('workspace-jobs.heavy', RunPlatformJob::class, static fn (RunPlatformJob $job): bool => $job->outboxId === $allId);
        Http::assertNothingSent();
        $this->assertDatabaseCount('mentions', 0);
        $this->assertDatabaseCount('report_snapshots', 2);
        $this->assertDatabaseHas('report_snapshots', ['workspace_id' => $workspace, 'status' => 'queued', 'summary' => null]);
    }

    public function test_daily_report_uses_its_requested_utc_day_even_if_processed_the_next_day(): void
    {
        Storage::fake('reports');
        $this->travelTo(Carbon::parse('2026-12-10T22:00:00Z'));
        $workspace = DB::table('workspaces')->insertGetId(['name' => 'Newsroom']);
        foreach (['2026-12-09 23:59:59.999999+00', '2026-12-10 00:00:00.000000+00', '2026-12-10 23:59:59.999999+00', '2026-12-11 00:00:00.000000+00'] as $i => $date) {
            DB::table('mentions')->insert([
                'workspace_id' => $workspace,
                'source_key' => 'paged',
                'external_id' => "boundary-{$i}",
                'version' => 1,
                'published_at' => $date,
                'text' => 'Boundary publication',
            ]);
        }
        $this->artisan('reports:generate', ['workspace' => $workspace, '--period' => 'daily'])->assertSuccessful();
        $this->artisan('reports:generate', ['workspace' => $workspace])->assertSuccessful();
        $this->travel(1)->days();

        foreach (DB::table('job_outbox')->get() as $row) {
            (new RunPlatformJob($row->id))->handle(app(ReportExports::class), app(SyncMentions::class));
        }

        $daily = DB::table('report_snapshots')->where('report_day', '2026-12-10')->value('summary');
        $all = DB::table('report_snapshots')->whereNull('report_day')->value('summary');
        self::assertSame(['total_mentions' => 2, 'by_source' => ['paged' => 2]], json_decode($daily, true, flags: JSON_THROW_ON_ERROR));
        self::assertSame(['total_mentions' => 4, 'by_source' => ['paged' => 4]], json_decode($all, true, flags: JSON_THROW_ON_ERROR));
    }

    public function test_a_report_counts_only_its_workspace_and_a_repeat_preserves_the_snapshot(): void
    {
        $workspace = DB::table('workspaces')->insertGetId(['name' => 'Newsroom']);
        $other = DB::table('workspaces')->insertGetId(['name' => 'Research']);
        self::insertMention($workspace, 'paged', 'post-1');
        self::insertMention($workspace, 'paged', 'post-2');
        self::insertMention($workspace, 'cursor', 'post-1');
        self::insertMention($other, 'paged', 'post-1');
        $id = Str::uuid()->toString();
        $job = new GenerateReportJob($id, $workspace);
        Storage::fake('reports');
        $exports = app(ReportExports::class);

        $job->handle($exports);
        $exportKey = DB::table('report_snapshots')->where('id', $id)->value('export_key');
        self::insertMention($workspace, 'webhook', 'post-3');
        $job->handle($exports);

        $this->assertDatabaseCount('report_snapshots', 1);
        $this->assertDatabaseHas('report_snapshots', ['id' => $id, 'workspace_id' => $workspace, 'status' => 'ready', 'export_key' => $exportKey]);
        self::assertCount(2, Storage::disk('reports')->allFiles($id));
        $summary = (string) DB::table('report_snapshots')->where('id', $id)->value('summary');
        self::assertSame(['total_mentions' => 3, 'by_source' => ['cursor' => 1, 'paged' => 2]],
            json_decode($summary, true, flags: JSON_THROW_ON_ERROR));
    }

    private static function insertMention(int $workspaceId, string $sourceKey, string $externalId): void
    {
        DB::table('mentions')->insert([
            'workspace_id' => $workspaceId,
            'source_key' => $sourceKey,
            'external_id' => $externalId,
            'version' => 1,
            'published_at' => '2026-11-24 09:00:00+00:00',
            'text' => 'Example publication',
        ]);
    }
}
