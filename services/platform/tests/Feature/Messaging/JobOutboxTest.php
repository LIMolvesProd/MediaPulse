<?php

declare(strict_types=1);

namespace Tests\Feature\Messaging;

use App\Modules\Ingestion\Infrastructure\SyncMentions;
use App\Modules\Messaging\Application\JobOutbox;
use App\Modules\Messaging\Application\RunPlatformJob;
use App\Modules\Reporting\Application\ReportExports;
use App\Modules\Reporting\Application\ReportQuota;
use App\Modules\Reporting\Application\RequestReport;
use App\Modules\Reporting\Domain\ReportQuotaExhausted;
use Illuminate\Contracts\Queue\Queue as QueueContract;
use Illuminate\Foundation\Testing\RefreshDatabase;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\Http;
use Illuminate\Support\Facades\Queue;
use Illuminate\Support\Facades\Storage;
use Mockery;
use RuntimeException;
use Tests\TestCase;

final class JobOutboxTest extends TestCase
{
    use RefreshDatabase;

    public function test_request_persists_report_and_outbox_before_talking_to_rabbitmq(): void
    {
        Queue::fake();
        $workspace = DB::table('workspaces')->insertGetId(['name' => 'Newsroom']);
        $id = app(RequestReport::class)->run($workspace);

        Queue::assertNothingPushed();
        $this->assertDatabaseHas('report_snapshots', ['id' => $id, 'status' => 'queued']);
        $this->assertDatabaseHas('job_outbox', ['kind' => 'report', 'report_id' => $id, 'published_at' => null]);
    }

    public function test_broker_failure_keeps_the_job_pending_and_the_reservation_intact(): void
    {
        $workspace = DB::table('workspaces')->insertGetId(['name' => 'Newsroom']);
        $id = app(RequestReport::class)->run($workspace);
        $outbox = app(JobOutbox::class);
        $broker = Mockery::mock(QueueContract::class);
        Queue::shouldReceive('connection')->once()->with('rabbitmq')->andReturn($broker);
        $error = new RuntimeException('No broker confirmation.');
        $broker->shouldReceive('pushOn')->once()->with(JobOutbox::queue(), Mockery::type(RunPlatformJob::class))->andThrow($error);

        try {
            $outbox->publishNext();
            self::fail('The failed publication must be reported.');
        } catch (RuntimeException $actual) {
            self::assertSame($error, $actual);
        }

        $this->assertDatabaseHas('job_outbox', ['report_id' => $id, 'published_at' => null]);
        $this->assertDatabaseHas('report_snapshots', ['id' => $id, 'status' => 'queued']);
        self::assertSame(1, app(ReportQuota::class)->available($workspace)['free']);

        Queue::fake();
        self::assertTrue($outbox->publishNext());
        self::assertFalse($outbox->publishNext());
        Queue::assertPushed(RunPlatformJob::class, 1);
    }

    public function test_rollback_removes_both_the_report_and_its_outbox_entry(): void
    {
        $workspace = DB::table('workspaces')->insertGetId(['name' => 'Newsroom']);
        DB::beginTransaction();
        app(RequestReport::class)->run($workspace);
        DB::rollBack();

        $this->assertDatabaseCount('report_snapshots', 0);
        $this->assertDatabaseCount('job_outbox', 0);
    }

    public function test_replay_reacquires_quota_and_the_same_message_only_completes_once(): void
    {
        Storage::fake('reports');
        $workspace = DB::table('workspaces')->insertGetId(['name' => 'Newsroom']);
        $reportId = app(RequestReport::class)->run($workspace);
        $id = (string) DB::table('job_outbox')->where('report_id', $reportId)->value('id');
        $initial = new RunPlatformJob($id);
        $initial->failed(new RuntimeException('The report failed.'));
        $quota = app(ReportQuota::class);
        self::assertSame(2, $quota->available($workspace)['free']);

        $outbox = app(JobOutbox::class);
        $outbox->replay($id, $quota);
        $outbox->replay($id, $quota);
        $this->assertDatabaseCount('job_outbox', 2);
        $this->assertDatabaseHas('report_snapshots', ['id' => $reportId, 'status' => 'queued', 'quota_source' => 'free']);
        self::assertSame(1, $quota->available($workspace)['free']);

        $exports = app(ReportExports::class);
        $sync = app(SyncMentions::class);
        $initial->handle($exports, $sync);
        $this->assertDatabaseHas('report_snapshots', ['id' => $reportId, 'status' => 'queued']);
        $retryId = (string) DB::table('job_outbox')->where('replay_of', $id)->value('id');
        $retry = new RunPlatformJob($retryId);
        $retry->handle($exports, $sync);
        $exportKey = DB::table('report_snapshots')->where('id', $reportId)->value('export_key');
        $retry->handle($exports, $sync);

        $this->assertDatabaseHas('report_snapshots', ['id' => $reportId, 'status' => 'ready', 'export_key' => $exportKey]);
        self::assertCount(2, Storage::disk('reports')->allFiles($reportId));
        self::assertSame(1, $quota->available($workspace)['free']);
    }

    public function test_failed_report_stays_failed_if_replay_cannot_reserve_quota(): void
    {
        $workspace = DB::table('workspaces')->insertGetId(['name' => 'Newsroom']);
        $reports = app(RequestReport::class);
        $reportId = $reports->run($workspace);
        $id = (string) DB::table('job_outbox')->where('report_id', $reportId)->value('id');
        (new RunPlatformJob($id))->failed(new RuntimeException('The report failed.'));
        $reports->run($workspace);
        $reports->run($workspace);

        try {
            app(JobOutbox::class)->replay($id, app(ReportQuota::class));
            self::fail('A replay should require available quota.');
        } catch (ReportQuotaExhausted) {
            $this->assertDatabaseHas('report_snapshots', ['id' => $reportId, 'status' => 'failed']);
            $this->assertDatabaseMissing('job_outbox', ['replay_of' => $id]);
        }
    }

    public function test_redelivering_a_completed_sync_does_not_fetch_its_source_again(): void
    {
        config(['ingestion.simulator_url' => 'http://simulator']);
        Http::preventStrayRequests();
        Http::fake(['http://simulator/sources/paged/mentions*' => Http::response(['items' => [], 'next_page' => null])]);
        $workspace = DB::table('workspaces')->insertGetId(['name' => 'Newsroom']);
        $this->artisan('mentions:sync', ['workspace' => $workspace, 'source' => 'paged'])->assertSuccessful();
        $id = (string) DB::table('job_outbox')->where('workspace_id', $workspace)->value('id');

        $job = new RunPlatformJob($id);
        $job->handle(app(ReportExports::class), app(SyncMentions::class));
        $job->handle(app(ReportExports::class), app(SyncMentions::class));

        Http::assertSentCount(1);
        $this->assertDatabaseHas('mention_checkpoints', ['workspace_id' => $workspace, 'revision' => 1]);
    }
}
