<?php

declare(strict_types=1);

namespace Tests\Feature\Messaging;

use App\Modules\Messaging\Application\JobOutbox;
use App\Modules\Messaging\Application\RunPlatformJob;
use App\Modules\Reporting\Application\GenerateReportJob;
use App\Modules\Reporting\Application\ReportExports;
use Illuminate\Foundation\Testing\RefreshDatabase;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\Http;
use Illuminate\Support\Facades\Queue;
use Illuminate\Support\Facades\Storage;
use Illuminate\Support\Str;
use Tests\TestCase;

final class PlatformJobsTest extends TestCase
{
    use RefreshDatabase;

    public function test_the_commands_submit_both_types_of_job_to_rabbitmq(): void
    {
        $workspace = DB::table('workspaces')->insertGetId(['name' => 'Newsroom']);
        config(['ingestion.simulator_url' => 'http://simulator']);
        Queue::fake();
        Http::fake();

        $this->artisan('mentions:sync', ['workspace' => $workspace, 'source' => 'paged'])->assertSuccessful();
        $this->artisan('reports:generate', ['workspace' => $workspace])->assertSuccessful();

        Queue::assertNothingPushed();
        $this->assertDatabaseHas('job_outbox', ['kind' => 'sync', 'workspace_id' => $workspace, 'source_key' => 'paged']);
        $this->assertDatabaseHas('job_outbox', ['kind' => 'report', 'workspace_id' => $workspace]);
        $this->artisan('jobs:publish-outbox', ['--once' => true])->assertSuccessful();
        Queue::assertPushed(RunPlatformJob::class, 2);
        Queue::assertPushedOn(JobOutbox::queue(), RunPlatformJob::class);
        Http::assertNothingSent();
        $this->assertDatabaseCount('mentions', 0);
        $this->assertDatabaseCount('report_snapshots', 1);
        $this->assertDatabaseHas('report_snapshots', ['workspace_id' => $workspace, 'status' => 'queued', 'summary' => null]);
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
