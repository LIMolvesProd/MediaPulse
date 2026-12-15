<?php

declare(strict_types=1);

namespace App\Modules\Reporting\Application;

use DateTimeImmutable;
use DateTimeZone;
use Illuminate\Database\Connection;

final class ReportMentionCounts
{
    /** @return array<string, int> */
    public static function forReport(Connection $database, int $workspaceId, ?string $firstDay, ?string $lastDay): array
    {
        $utc = new DateTimeZone('UTC');
        $first = $firstDay === null ? null : new DateTimeImmutable($firstDay, $utc);
        $end = $firstDay === null ? null : (new DateTimeImmutable($lastDay ?? $firstDay, $utc))->modify('+1 day');
        $today = now('UTC')->toImmutable()->startOfDay();
        $cutoff = $today->subDays(DailyMentionTotals::RETENTION_DAYS);
        $hotStart = $first === null ? $cutoff : max($first, $cutoff);
        $hotEnd = $end === null ? $today : min($end, $today);

        if ($database->getDriverName() !== 'pgsql' || $hotStart >= $hotEnd) {
            return self::raw($database, $workspaceId, $first, $end);
        }

        $rawRanges = '';
        $outside = [];
        if ($first === null || $first < $hotStart) {
            $rawRanges .= ' UNION ALL SELECT CAST(? AS timestamptz), CAST(? AS timestamptz)';
            array_push($outside, $first?->format(DATE_ATOM) ?? '-infinity', $hotStart->format(DATE_ATOM));
        }
        if ($end === null || $end > $hotEnd) {
            $rawRanges .= ' UNION ALL SELECT CAST(? AS timestamptz), CAST(? AS timestamptz)';
            array_push($outside, $hotEnd->format(DATE_ATOM), $end?->format(DATE_ATOM) ?? 'infinity');
        }

        // The ready rows and live counts must be read from the same database snapshot.
        return $database->transaction(static function () use ($database, $workspaceId, $hotStart, $hotEnd, $rawRanges, $outside): array {
            $database->statement('SET LOCAL jit = off');
            $rows = $database->select(<<<SQL
                WITH ready AS MATERIALIZED (
                    SELECT day, by_source
                    FROM mention_daily_totals
                    WHERE workspace_id = ? AND day >= ? AND day < ? AND built_revision = revision
                ), wanted AS (
                    SELECT CAST(? AS date) + n AS day FROM generate_series(0, CAST(? AS integer)) AS days(n)
                ), missing AS (
                    SELECT wanted.day, wanted.day - CAST(row_number() OVER (ORDER BY wanted.day) AS integer) AS run
                    FROM wanted WHERE NOT EXISTS (SELECT 1 FROM ready WHERE ready.day = wanted.day)
                ), raw_ranges AS MATERIALIZED (
                    SELECT CAST(min(day) AS timestamp) AT TIME ZONE 'UTC' AS first_at,
                           CAST(max(day) + 1 AS timestamp) AT TIME ZONE 'UTC' AS end_at
                    FROM missing GROUP BY run
                    {$rawRanges}
                ), counts AS (
                    SELECT source_key, CAST(total AS bigint) AS total
                    FROM ready CROSS JOIN LATERAL jsonb_each_text(CAST(by_source AS jsonb)) AS buckets(source_key, total)
                    UNION ALL
                    SELECT live.source_key, live.total
                    FROM raw_ranges CROSS JOIN LATERAL (
                        SELECT mentions.source_key, count(*) AS total
                        FROM mentions
                        WHERE workspace_id = ? AND published_at >= raw_ranges.first_at AND published_at < raw_ranges.end_at
                        GROUP BY mentions.source_key
                    ) AS live
                )
                SELECT source_key, sum(total) AS total FROM counts GROUP BY source_key ORDER BY source_key
                SQL, [
                $workspaceId,
                $hotStart->format('Y-m-d'),
                $hotEnd->format('Y-m-d'),
                $hotStart->format('Y-m-d'),
                $hotStart->diff($hotEnd)->days - 1,
                ...$outside,
                $workspaceId,
            ]);

            return collect($rows)->pluck('total', 'source_key')->map(static fn (mixed $count): int => (int) $count)->all();
        });
    }

    /** @return array<string, int> */
    public static function raw(Connection $database, int $workspaceId, ?DateTimeImmutable $first, ?DateTimeImmutable $end): array
    {
        $query = $database->table('mentions')->where('workspace_id', $workspaceId);
        if ($first !== null && $end !== null) {
            $format = $database->getDriverName() === 'pgsql' ? 'Y-m-d H:i:sP' : 'Y-m-d H:i:s';
            $query->where('published_at', '>=', $first->format($format))
                ->where('published_at', '<', $end->format($format));
        }

        return $query->selectRaw('source_key, count(*) as total')
            ->groupBy('source_key')
            ->orderBy('source_key')
            ->pluck('total', 'source_key')
            ->map(static fn (mixed $count): int => (int) $count)
            ->all();
    }
}
