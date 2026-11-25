<?php

declare(strict_types=1);

namespace App\Modules\Reporting\Application;

use Illuminate\Contracts\Queue\ShouldQueue;
use Illuminate\Foundation\Queue\Queueable;
use Illuminate\Support\Facades\DB;

final class GenerateReportJob implements ShouldQueue
{
    use Queueable;

    public function __construct(public readonly string $reportId, public readonly int $workspaceId)
    {
        $this->onConnection('rabbitmq');
    }

    public function handle(): void
    {
        $counts = DB::table('mentions')
            ->where('workspace_id', $this->workspaceId)
            ->selectRaw('source_key, count(*) as total')
            ->groupBy('source_key')
            ->orderBy('source_key')
            ->pluck('total', 'source_key')
            ->map(static fn (mixed $count): int => (int) $count)
            ->all();

        DB::table('report_snapshots')->insertOrIgnore([
            'id' => $this->reportId,
            'workspace_id' => $this->workspaceId,
            'summary' => json_encode([
                'total_mentions' => array_sum($counts),
                'by_source' => (object) $counts,
            ], JSON_THROW_ON_ERROR),
        ]);
    }
}
