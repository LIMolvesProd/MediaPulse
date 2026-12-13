<?php

declare(strict_types=1);

namespace App\Modules\Reporting\Application;

use App\Modules\Messaging\Application\JobOutbox;
use App\Modules\Reporting\Domain\ReportPeriod;
use App\Modules\Reporting\Domain\ReportStatus;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\Validator;
use Illuminate\Support\Str;

final class RequestReport
{
    public function __construct(private readonly ReportQuota $quota, private readonly JobOutbox $outbox) {}

    public function run(int $workspaceId, ReportPeriod $period = ReportPeriod::All, ?string $from = null, ?string $to = null): string
    {
        $id = Str::uuid()->toString();
        $dates = match ($period) {
            ReportPeriod::All => ['from' => null, 'to' => null],
            ReportPeriod::Daily => ['from' => now('UTC')->toDateString(), 'to' => null],
            ReportPeriod::Range => Validator::validate(['from' => $from, 'to' => $to], [
                'from' => ['bail', 'required', 'date_format:Y-m-d', 'after_or_equal:0001-01-01'],
                'to' => ['bail', 'required', 'date_format:Y-m-d', 'after_or_equal:from'],
            ], [
                'from.required' => 'Укажи начало периода.',
                'from.date_format' => 'Укажи корректную дату начала.',
                'from.after_or_equal' => 'Укажи корректную дату начала.',
                'to.required' => 'Укажи конец периода.',
                'to.date_format' => 'Укажи корректную дату конца.',
                'to.after_or_equal' => 'Конец периода должен быть не раньше начала.',
            ]),
        };
        DB::transaction(function () use ($id, $workspaceId, $dates): void {
            DB::table('workspaces')->where('id', $workspaceId)->lockForUpdate()->firstOrFail(['id']);

            DB::table('report_snapshots')->insert([
                'id' => $id,
                'workspace_id' => $workspaceId,
                'report_day' => $dates['from'],
                'report_end_day' => $dates['to'],
                'status' => ReportStatus::Queued->value,
                'quota_source' => $this->quota->sourceForNewReport($workspaceId)->value,
            ]);
            $this->outbox->report($workspaceId, $id);
        });

        return $id;
    }
}
