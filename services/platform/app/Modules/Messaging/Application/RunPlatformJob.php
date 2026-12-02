<?php

declare(strict_types=1);

namespace App\Modules\Messaging\Application;

use App\Modules\Ingestion\Application\SyncMentionsJob;
use App\Modules\Ingestion\Infrastructure\SyncMentions;
use App\Modules\Messaging\Infrastructure\ManualAckRabbitJob;
use App\Modules\Reporting\Application\GenerateReportJob;
use App\Modules\Reporting\Application\ReportExports;
use Illuminate\Contracts\Queue\ShouldQueue;
use Illuminate\Foundation\Queue\Queueable;
use Illuminate\Support\Facades\DB;
use LogicException;
use Throwable;

final class RunPlatformJob implements ShouldQueue
{
    use Queueable;

    public int $tries = 3;

    public int $timeout = 120;

    public function __construct(public readonly string $outboxId)
    {
        $this->onConnection('rabbitmq');
    }

    /** @return list<int> */
    public function backoff(): array
    {
        return [5, 15];
    }

    public function handle(ReportExports $exports, SyncMentions $sync): void
    {
        $terminalDelivery = false;
        $error = DB::transaction(function () use ($exports, $sync, &$terminalDelivery): ?Throwable {
            $rows = DB::table('job_outbox')->where('id', $this->outboxId);
            $row = $rows->lockForUpdate()->first();
            if ($row === null || $row->completed_at !== null) {
                return null;
            }
            if ($row->failed_at !== null) {
                $terminalDelivery = ! DB::table('job_outbox')->where('replay_of', $this->outboxId)->exists();

                return null;
            }

            try {
                match ($row->kind) {
                    'report' => (new GenerateReportJob($row->report_id, (int) $row->workspace_id))->handle($exports),
                    'sync' => (new SyncMentionsJob((int) $row->workspace_id, $row->source_key))->handle($sync),
                    default => throw new LogicException('Unknown Platform outbox job.'),
                };
            } catch (Throwable $error) {
                // A failed sync may still have imported earlier pages successfully.
                return $error;
            }

            $rows->update(['completed_at' => now()]);

            return null;
        });

        if ($error !== null) {
            throw $error;
        }
        if ($terminalDelivery && $this->job instanceof ManualAckRabbitJob) {
            $this->job->deadLetter();
        }
    }

    public function failed(?Throwable $error): void
    {
        DB::transaction(function () use ($error): void {
            $rows = DB::table('job_outbox')->where('id', $this->outboxId);
            $row = $rows->lockForUpdate()->first();
            if ($row === null || $row->completed_at !== null || $row->failed_at !== null) {
                return;
            }

            if ($row->kind === 'report') {
                (new GenerateReportJob($row->report_id, (int) $row->workspace_id))->failed($error);
            }
            $rows->update(['failed_at' => now()]);
        });
    }
}
