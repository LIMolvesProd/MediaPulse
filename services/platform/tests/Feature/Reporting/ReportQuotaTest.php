<?php

declare(strict_types=1);

namespace Tests\Feature\Reporting;

use App\Models\User;
use App\Modules\Identity\Domain\Workspace;
use App\Modules\Purchases\Application\PackageOrders;
use App\Modules\Reporting\Application\GenerateReportJob;
use App\Modules\Reporting\Application\ReportExports;
use App\Modules\Reporting\Application\RequestReport;
use App\Modules\Reporting\Domain\ReportQuotaExhausted;
use Illuminate\Foundation\Testing\RefreshDatabase;
use Illuminate\Support\Facades\Bus;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\Queue;
use Illuminate\Support\Facades\Storage;
use Illuminate\Support\Str;
use Mockery;
use RuntimeException;
use Tests\TestCase;

final class ReportQuotaTest extends TestCase
{
    use RefreshDatabase;

    public function test_two_queued_reports_reserve_the_free_quota(): void
    {
        Queue::fake();
        $user = User::factory()->create();
        $workspace = Workspace::create(['name' => 'Newsroom']);
        $workspace->members()->attach($user);
        $url = "/workspaces/{$workspace->id}/reports";

        $this->actingAs($user)->post($url)->assertRedirect($url)->assertSessionHasNoErrors();
        $this->post($url)->assertRedirect($url)->assertSessionHasNoErrors();
        $this->post($url)->assertRedirect($url)->assertSessionHasErrors(['report' => 'Квота отчётов исчерпана.']);

        $this->assertDatabaseCount('report_snapshots', 2);
        Queue::assertPushed(GenerateReportJob::class, 2);
    }

    public function test_success_spends_quota_and_a_permanent_failure_releases_it_once(): void
    {
        Queue::fake();
        Storage::fake('reports');
        $workspace = Workspace::create(['name' => 'Newsroom']);
        $reports = app(RequestReport::class);
        $readyId = $reports->run($workspace->id);
        $failedId = $reports->run($workspace->id);
        $ready = new GenerateReportJob($readyId, $workspace->id);
        $failed = new GenerateReportJob($failedId, $workspace->id);
        $exports = app(ReportExports::class);
        $error = new RuntimeException('Export failed permanently.');

        $ready->handle($exports);
        $exportKey = DB::table('report_snapshots')->where('id', $readyId)->value('export_key');
        $ready->handle($exports);
        $ready->failed($error);
        $failed->failed($error);
        $failed->failed($error);
        $failed->handle($exports);

        $this->assertDatabaseHas('report_snapshots', ['id' => $readyId, 'status' => 'ready', 'export_key' => $exportKey]);
        $this->assertDatabaseHas('report_snapshots', ['id' => $failedId, 'status' => 'failed', 'export_key' => null]);
        $reports->run($workspace->id);
        Queue::assertPushed(GenerateReportJob::class, 3);

        $this->expectException(ReportQuotaExhausted::class);
        $reports->run($workspace->id);
    }

    public function test_a_dispatch_failure_releases_the_reservation(): void
    {
        $workspace = Workspace::create(['name' => 'Newsroom']);
        $reports = app(RequestReport::class);
        $error = new RuntimeException('Broker unavailable.');
        Bus::shouldReceive('dispatch')->once()->with(Mockery::type(GenerateReportJob::class))->andThrow($error);

        try {
            $reports->run($workspace->id);
            self::fail('The dispatch error should reach the caller.');
        } catch (RuntimeException $actual) {
            self::assertSame($error, $actual);
        }

        $this->assertDatabaseHas('report_snapshots', ['workspace_id' => $workspace->id, 'status' => 'failed']);
        Bus::fake();
        $reports->run($workspace->id);
        $reports->run($workspace->id);
        Bus::assertDispatchedTimes(GenerateReportJob::class, 2);
    }

    public function test_only_activated_packages_add_quota_to_their_workspace(): void
    {
        Queue::fake();
        $orders = app(PackageOrders::class);
        $workspace = Workspace::create(['name' => 'Newsroom']);
        $other = Workspace::create(['name' => 'Other']);
        $orderId = (string) $orders->create($workspace->id, 'reports-10', 'order')['id'];
        $paymentId = Str::uuid()->toString();
        $orders->execute($orderId, 'reserve', 'reserve', $paymentId, 'held');

        foreach ([$workspace, $other] as $space) {
            $this->artisan('reports:generate', ['workspace' => $space->id])->assertSuccessful();
            $this->artisan('reports:generate', ['workspace' => $space->id])->assertSuccessful();
            $this->artisan('reports:generate', ['workspace' => $space->id])->assertFailed();
        }

        $orders->execute($orderId, 'activate', 'activate', $paymentId, 'captured');
        $orders->execute($orderId, 'activate', 'activate', $paymentId, 'captured');
        $this->artisan('reports:generate', ['workspace' => $other->id])->assertFailed();

        for ($i = 0; $i < 10; $i++) {
            $this->artisan('reports:generate', ['workspace' => $workspace->id])->assertSuccessful();
        }

        $this->artisan('reports:generate', ['workspace' => $workspace->id])->assertFailed();
        $this->assertDatabaseCount('report_snapshots', 14);
        self::assertSame(10, DB::table('report_snapshots')->where('workspace_id', $workspace->id)->where('quota_source', 'paid')->count());
    }

    public function test_migration_counts_at_most_two_ready_reports_and_preserves_queued_reports(): void
    {
        Queue::fake();
        Storage::fake('reports');
        $migration = require database_path('migrations/2026_11_30_000000_add_quota_source_to_report_snapshots.php');
        $migration->down();

        $workspaces = [];
        foreach ([0, 1, 3] as $count) {
            $workspace = Workspace::create(['name' => "Workspace {$count}"]);
            $workspaces[$count] = $workspace;
            for ($i = 0; $i < $count; $i++) {
                $this->insertLegacyReport($workspace->id, 'ready');
            }
        }

        $workspaceId = $workspaces[0]->id;
        $queuedReport = new GenerateReportJob($this->insertLegacyReport($workspaceId, 'queued'), $workspaceId);

        $migration->up();
        $queuedReport->handle(app(ReportExports::class));
        $migration->up();
        $this->assertDatabaseHas('report_snapshots', [
            'id' => $queuedReport->reportId, 'status' => 'ready', 'quota_source' => 'exempt',
        ]);
        $this->assertDatabaseCount('report_snapshots', 5);

        foreach ([0 => 2, 1 => 1, 3 => 0] as $pastReports => $available) {
            $workspace = $workspaces[$pastReports];
            for ($i = 0; $i < $available; $i++) {
                $this->artisan('reports:generate', ['workspace' => $workspace->id])->assertSuccessful();
            }

            $this->artisan('reports:generate', ['workspace' => $workspace->id])->assertFailed();
        }
    }

    private function insertLegacyReport(int $workspaceId, string $status): string
    {
        $id = Str::uuid()->toString();
        DB::table('report_snapshots')->insert([
            'id' => $id,
            'workspace_id' => $workspaceId,
            'status' => $status,
            'summary' => $status === 'ready' ? '{"total_mentions":0,"by_source":{}}' : null,
        ]);

        return $id;
    }
}
