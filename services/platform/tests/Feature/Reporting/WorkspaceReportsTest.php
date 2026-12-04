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
