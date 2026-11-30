<?php

declare(strict_types=1);

namespace App\Modules\Reporting\Application;

use App\Modules\Reporting\Domain\ReportStatus;
use Illuminate\Support\Facades\Bus;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Str;
use Throwable;

final class RequestReport
{
    public function __construct(private readonly ReportQuota $quota) {}

    public function run(int $workspaceId): string
    {
        $id = Str::uuid()->toString();
        DB::transaction(function () use ($id, $workspaceId): void {
            DB::table('workspaces')->where('id', $workspaceId)->lockForUpdate()->firstOrFail(['id']);

            DB::table('report_snapshots')->insert([
                'id' => $id,
                'workspace_id' => $workspaceId,
                'status' => ReportStatus::Queued->value,
                'quota_source' => $this->quota->sourceForNewReport($workspaceId)->value,
            ]);
        });

        try {
            Bus::dispatch(new GenerateReportJob($id, $workspaceId));
        } catch (Throwable $error) {
            DB::table('report_snapshots')->where('id', $id)->where('status', ReportStatus::Queued->value)
                ->update(['status' => ReportStatus::Failed->value]);

            throw $error;
        }

        return $id;
    }
}
