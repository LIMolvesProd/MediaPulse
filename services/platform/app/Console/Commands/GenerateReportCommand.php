<?php

declare(strict_types=1);

namespace App\Console\Commands;

use App\Modules\Reporting\Application\RequestReport;
use App\Modules\Reporting\Domain\ReportPeriod;
use App\Modules\Reporting\Domain\ReportQuotaExhausted;
use Illuminate\Console\Command;
use Illuminate\Support\Facades\DB;
use Illuminate\Validation\ValidationException;
use Throwable;

final class GenerateReportCommand extends Command
{
    protected $signature = 'reports:generate
        {workspace : Workspace ID}
        {--period=all : all, daily (current UTC day), or range}
        {--from= : First day for range, YYYY-MM-DD}
        {--to= : Last day for range, YYYY-MM-DD}';

    protected $description = 'Queue a summary of the workspace mentions';

    public function handle(RequestReport $reports): int
    {
        $workspace = filter_var($this->argument('workspace'), FILTER_VALIDATE_INT, ['options' => ['min_range' => 1]]);
        if ($workspace === false || ! DB::table('workspaces')->where('id', $workspace)->exists()) {
            $this->error('Provide an existing workspace ID.');

            return self::FAILURE;
        }

        $period = ReportPeriod::tryFrom($this->option('period'));
        if ($period === null) {
            $this->error('Choose the all, daily or range report period.');

            return self::FAILURE;
        }

        try {
            $reportId = $reports->run($workspace, $period, $this->option('from'), $this->option('to'));
        } catch (ReportQuotaExhausted|ValidationException $error) {
            $this->error($error->getMessage());

            return self::FAILURE;
        } catch (Throwable $error) {
            report($error);
            $this->error('Could not queue the report.');

            return self::FAILURE;
        }

        $this->info("Queued report {$reportId}.");

        return self::SUCCESS;
    }
}
