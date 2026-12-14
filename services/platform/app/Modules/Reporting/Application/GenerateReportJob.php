<?php

declare(strict_types=1);

namespace App\Modules\Reporting\Application;

use App\Modules\Reporting\Domain\ReportStatus;
use DateTimeImmutable;
use DateTimeZone;
use Illuminate\Contracts\Queue\ShouldQueue;
use Illuminate\Database\Connection;
use Illuminate\Database\Query\Builder;
use Illuminate\Foundation\Queue\Queueable;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\Log;
use Illuminate\Support\Str;
use PDOException;
use Throwable;

final class GenerateReportJob implements ShouldQueue
{
    use Queueable;

    public function __construct(public readonly string $reportId, public readonly int $workspaceId)
    {
        $this->onConnection('rabbitmq');
    }

    public function handle(ReportExports $exports): void
    {
        $replicaReference = $this->replicaReference();

        DB::table('report_snapshots')->insertOrIgnore([
            'id' => $this->reportId,
            'workspace_id' => $this->workspaceId,
            'status' => ReportStatus::Queued->value,
        ]);

        $report = $this->unfinishedReport();
        if ($report->update(['status' => ReportStatus::Running->value]) === 0) {
            return;
        }

        $snapshot = $report->first(['summary', 'report_day', 'report_end_day']);
        if ($snapshot === null) {
            return;
        }
        $summary = $snapshot->summary === null
            ? $this->summarize($snapshot->report_day, $snapshot->report_end_day, $replicaReference)
            : json_decode((string) $snapshot->summary, true, flags: JSON_THROW_ON_ERROR);
        $key = Str::uuid()->toString();

        try {
            $exports->store($this->reportId, $key, $summary);
        } catch (Throwable $error) {
            rescue(fn () => $exports->discard($this->reportId, $key));

            throw $error;
        }

        $published = $report->update([
            'summary' => json_encode([
                'total_mentions' => $summary['total_mentions'],
                'by_source' => (object) $summary['by_source'],
            ], JSON_THROW_ON_ERROR),
            'export_key' => $key,
            'status' => ReportStatus::Ready->value,
        ]);
        if ($published === 0) {
            rescue(fn () => $exports->discard($this->reportId, $key));
        }
    }

    public function failed(?Throwable $error): void
    {
        $this->unfinishedReport()->update(['status' => ReportStatus::Failed->value]);
    }

    private function unfinishedReport(): Builder
    {
        return DB::table('report_snapshots')
            ->where('id', $this->reportId)
            ->where('workspace_id', $this->workspaceId)
            ->whereIn('status', [ReportStatus::Queued->value, ReportStatus::Running->value])
            ->whereNull('export_key');
    }

    /** @return array{position: string, checked_at: string}|null */
    private function replicaReference(): ?array
    {
        $primary = DB::connection();
        $replicaConfigured = config('database.connections.reports_replica.host') || config('database.connections.reports_replica.url');
        if ($primary->getDriverName() !== 'pgsql' || ! $replicaConfigured) {
            return null;
        }

        // Sample before writing the report status so the replica can be caught up on an idle database.
        $reference = $primary->selectOne('SELECT pg_current_wal_insert_lsn() AS position, clock_timestamp() AS checked_at', [], false);

        return ['position' => $reference->position, 'checked_at' => $reference->checked_at];
    }

    /**
     * @param  array{position: string, checked_at: string}|null  $replicaReference
     * @return array{total_mentions: int, by_source: array<string, int>}
     */
    private function summarize(?string $firstDay, ?string $lastDay, ?array $replicaReference): array
    {
        if ($replicaReference !== null) {
            $maxLagMs = (int) config('database.connections.reports_replica.max_lag_ms');

            try {
                $replica = DB::connection('reports_replica');
                $state = $replica->selectOne(<<<'SQL'
                    SELECT CASE
                        WHEN NOT pg_is_in_recovery() THEN 0
                        WHEN pg_last_wal_replay_lsn() >= CAST(? AS pg_lsn) THEN 1
                        WHEN CAST(? AS timestamptz) - pg_last_xact_replay_timestamp()
                            <= CAST(? AS integer) * INTERVAL '1 millisecond' THEN 1
                        ELSE 0
                    END AS usable
                    SQL, [$replicaReference['position'], $replicaReference['checked_at'], $maxLagMs]);
                if ((int) $state->usable === 1) {
                    return $this->countMentions($replica, $firstDay, $lastDay);
                }
            } catch (PDOException $error) {
                Log::warning('Could not read report mentions from the replica', ['sqlstate' => $error->getCode()]);
            }
        }

        return $this->countMentions(DB::connection(), $firstDay, $lastDay);
    }

    /** @return array{total_mentions: int, by_source: array<string, int>} */
    private function countMentions(Connection $database, ?string $firstDay, ?string $lastDay): array
    {
        $query = $database->table('mentions')->where('workspace_id', $this->workspaceId);
        if ($firstDay !== null) {
            $utc = new DateTimeZone('UTC');
            $start = new DateTimeImmutable($firstDay, $utc);
            $end = (new DateTimeImmutable($lastDay ?? $firstDay, $utc))->modify('+1 day');
            $format = $database->getDriverName() === 'pgsql' ? 'Y-m-d H:i:sP' : 'Y-m-d H:i:s';
            $query->where('published_at', '>=', $start->format($format))
                ->where('published_at', '<', $end->format($format));
        }

        $counts = $query->selectRaw('source_key, count(*) as total')
            ->groupBy('source_key')
            ->orderBy('source_key')
            ->pluck('total', 'source_key')
            ->map(static fn (mixed $count): int => (int) $count)
            ->all();

        return ['total_mentions' => array_sum($counts), 'by_source' => $counts];
    }
}
