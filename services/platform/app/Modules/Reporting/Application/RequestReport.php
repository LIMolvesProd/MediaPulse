<?php

declare(strict_types=1);

namespace App\Modules\Reporting\Application;

use App\Modules\Messaging\Application\JobOutbox;
use App\Modules\Reporting\Domain\ReportStatus;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Str;

final class RequestReport
{
    public function __construct(private readonly ReportQuota $quota, private readonly JobOutbox $outbox) {}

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
            $this->outbox->report($workspaceId, $id);
        });

        return $id;
    }
}
