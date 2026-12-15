<?php

declare(strict_types=1);

namespace App\Modules\Reporting\Application;

use Carbon\CarbonImmutable;
use Illuminate\Support\Facades\DB;

final class DailyMentionTotals
{
    public const int RETENTION_DAYS = 90;

    private const int BATCH_SIZE = 30;

    /** @param list<string> $days UTC calendar dates */
    public function markChanged(int $workspaceId, array $days): void
    {
        $cutoff = now('UTC')->subDays(self::RETENTION_DAYS)->toDateString();
        $dates = [];
        foreach (array_unique($days) as $day) {
            if ($day >= $cutoff) {
                $dates[$day] = ['workspace_id' => $workspaceId, 'day' => $day, 'revision' => 1];
            }
        }
        ksort($dates);

        DB::table('mention_daily_totals')->upsert(
            array_values($dates),
            ['workspace_id', 'day'],
            ['revision' => DB::raw('mention_daily_totals.revision + 1')],
        );
    }

    public function refresh(): int
    {
        $today = now('UTC')->toImmutable()->startOfDay();
        $first = $today->subDays(self::RETENTION_DAYS);
        $connection = DB::connection();
        $totals = $connection->table('mention_daily_totals');
        (clone $totals)->where('day', '<', $first->toDateString())->delete();
        $this->scheduleMissingDays($today);

        $pending = $totals->where('day', '>=', $first->toDateString())
            ->where('day', '<', $today->toDateString())
            ->where(static fn ($query) => $query->whereNull('built_revision')->orWhereColumn('built_revision', '<>', 'revision'))
            ->orderByDesc('day')
            ->orderBy('workspace_id')
            ->limit(self::BATCH_SIZE)
            ->get(['workspace_id', 'day', 'revision']);

        $published = 0;
        foreach ($pending as $item) {
            $workspaceId = (int) $item->workspace_id;
            $day = CarbonImmutable::parse($item->day, 'UTC');
            $counts = ReportMentionCounts::raw($connection, $workspaceId, $day, $day->addDay());
            $published += (int) $this->publish($workspaceId, $item->day, (int) $item->revision, $counts);
        }

        return $published;
    }

    /** @param array<string, int> $counts */
    public function publish(int $workspaceId, string $day, int $revision, array $counts): bool
    {
        return DB::table('mention_daily_totals')
            ->where(['workspace_id' => $workspaceId, 'day' => $day, 'revision' => $revision])
            ->where(static fn ($query) => $query->whereNull('built_revision')->orWhereColumn('built_revision', '<>', 'revision'))
            ->update([
                'built_revision' => $revision,
                'by_source' => json_encode((object) $counts, JSON_THROW_ON_ERROR),
            ]) === 1;
    }

    private function scheduleMissingDays(CarbonImmutable $today): void
    {
        $date = DB::connection()->getDriverName() === 'pgsql'
            ? 'CAST(? AS date) - offsets.n'
            : "date(?, '-' || offsets.n || ' days')";

        DB::statement(<<<SQL
            WITH RECURSIVE offsets(n) AS (
                SELECT 1
                UNION ALL
                SELECT n + 1 FROM offsets WHERE n < ?
            ), days AS (
                SELECT {$date} AS day FROM offsets
            )
            INSERT INTO mention_daily_totals (workspace_id, day)
            SELECT workspaces.id, days.day
            FROM workspaces CROSS JOIN days
            WHERE NOT EXISTS (
                SELECT 1 FROM mention_daily_totals AS totals
                WHERE totals.workspace_id = workspaces.id AND totals.day = days.day
            )
            ORDER BY days.day DESC, workspaces.id
            LIMIT ?
            ON CONFLICT (workspace_id, day) DO NOTHING
            SQL, [self::RETENTION_DAYS, $today->toDateString(), self::BATCH_SIZE]);
    }
}
