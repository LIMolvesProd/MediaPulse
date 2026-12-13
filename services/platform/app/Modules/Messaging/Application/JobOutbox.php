<?php

declare(strict_types=1);

namespace App\Modules\Messaging\Application;

use App\Modules\Reporting\Application\ReportQuota;
use App\Modules\Reporting\Domain\ReportStatus;
use Illuminate\Database\Query\Builder;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\Queue;
use Illuminate\Support\Str;
use LogicException;
use stdClass;

final class JobOutbox
{
    public function report(int $workspaceId, string $reportId): void
    {
        $this->insert($workspaceId, 'report', $reportId, null);
    }

    public function sync(int $workspaceId, string $sourceKey): void
    {
        $this->insert($workspaceId, 'sync', null, $sourceKey);
    }

    public function publishNext(): bool
    {
        return DB::transaction(function (): bool {
            $row = DB::table('job_outbox')->whereNull('published_at')->orderBy('created_at')->orderBy('id')
                ->lockForUpdate()->first();
            if ($row === null) {
                return false;
            }

            // This row represents an already committed request. Wait for the broker inside this transaction.
            $lane = match ($row->kind) {
                'sync' => PlatformJobQueues::SHARED,
                'report' => DB::table('report_snapshots')
                    ->where('id', $row->report_id)
                    ->where('workspace_id', $row->workspace_id)
                    ->whereNotNull('report_day')
                    ->where(static fn (Builder $query): Builder => $query->whereNull('report_end_day')
                        ->orWhereColumn('report_day', 'report_end_day'))
                    ->exists() ? PlatformJobQueues::LIGHT : PlatformJobQueues::HEAVY,
                default => throw new LogicException('Unknown Platform outbox job.'),
            };
            Queue::connection('rabbitmq')->pushOn(PlatformJobQueues::name($lane), (new RunPlatformJob($row->id))->beforeCommit());
            DB::table('job_outbox')->where('id', $row->id)->update(['published_at' => now()]);

            return true;
        });
    }

    public function replay(string $id, ReportQuota $quota): void
    {
        DB::transaction(function () use ($id, $quota): void {
            $row = DB::table('job_outbox')->where('id', $id)->lockForUpdate()->first();
            if ($row === null || $row->completed_at !== null || DB::table('job_outbox')->where('replay_of', $id)->exists()) {
                return;
            }

            if ($row->kind === 'report' && ! $this->reopenReport($row, $quota)) {
                return;
            }

            DB::table('job_outbox')->where('id', $id)->whereNull('failed_at')->update(['failed_at' => now()]);
            $this->insert((int) $row->workspace_id, $row->kind, $row->report_id, $row->source_key, $id);
        });
    }

    private function reopenReport(stdClass $row, ReportQuota $quota): bool
    {
        DB::table('workspaces')->where('id', $row->workspace_id)->lockForUpdate()->firstOrFail(['id']);
        $report = DB::table('report_snapshots')->where('id', $row->report_id)->where('workspace_id', $row->workspace_id);
        $status = $report->value('status');
        if ($status === null || $status === ReportStatus::Ready->value) {
            return false;
        }

        if ($status === ReportStatus::Failed->value) {
            $report->update([
                'status' => ReportStatus::Queued->value,
                'quota_source' => $quota->sourceForNewReport((int) $row->workspace_id)->value,
            ]);
        }

        return true;
    }

    private function insert(int $workspaceId, string $kind, ?string $reportId, ?string $sourceKey, ?string $replayOf = null): void
    {
        DB::table('job_outbox')->insert([
            'id' => Str::uuid()->toString(),
            'workspace_id' => $workspaceId,
            'kind' => $kind,
            'report_id' => $reportId,
            'source_key' => $sourceKey,
            'replay_of' => $replayOf,
        ]);
    }
}
