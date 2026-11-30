<?php

declare(strict_types=1);

namespace App\Modules\Reporting\Application;

use App\Modules\Reporting\Domain\ReportQuotaExhausted;
use App\Modules\Reporting\Domain\ReportQuotaSource;
use App\Modules\Reporting\Domain\ReportStatus;
use Illuminate\Support\Facades\DB;

final class ReportQuota
{
    public const int FREE_REPORTS = 2;

    /**
     * The caller holds the workspace row lock until the report is inserted.
     */
    public function sourceForNewReport(int $workspaceId): ReportQuotaSource
    {
        $used = DB::table('report_snapshots')
            ->where('workspace_id', $workspaceId)
            ->whereIn('quota_source', [ReportQuotaSource::Free->value, ReportQuotaSource::Paid->value])
            ->whereIn('status', [ReportStatus::Queued->value, ReportStatus::Running->value, ReportStatus::Ready->value])
            ->groupBy('quota_source')
            ->selectRaw('quota_source, COUNT(*) AS total')
            ->pluck('total', 'quota_source');

        if ((int) $used->get(ReportQuotaSource::Free->value, 0) < self::FREE_REPORTS) {
            return ReportQuotaSource::Free;
        }

        $purchased = DB::table('package_orders')
            ->where('workspace_id', $workspaceId)
            ->where('package_status', 'active')
            ->sum('report_count');

        if ((int) $used->get(ReportQuotaSource::Paid->value, 0) < $purchased) {
            return ReportQuotaSource::Paid;
        }

        throw new ReportQuotaExhausted("Report quota exhausted for workspace {$workspaceId}.");
    }
}
