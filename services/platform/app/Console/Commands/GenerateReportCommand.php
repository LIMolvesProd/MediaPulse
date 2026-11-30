<?php

declare(strict_types=1);

namespace App\Console\Commands;

use App\Modules\Reporting\Application\RequestReport;
use App\Modules\Reporting\Domain\ReportQuotaExhausted;
use Illuminate\Console\Command;
use Illuminate\Support\Facades\DB;
use Throwable;

final class GenerateReportCommand extends Command
{
    protected $signature = 'reports:generate {workspace : Workspace ID}';

    protected $description = 'Queue a summary of the workspace mentions';

    public function handle(RequestReport $reports): int
    {
        $workspace = filter_var($this->argument('workspace'), FILTER_VALIDATE_INT, ['options' => ['min_range' => 1]]);
        if ($workspace === false || ! DB::table('workspaces')->where('id', $workspace)->exists()) {
            $this->error('Provide an existing workspace ID.');

            return self::FAILURE;
        }

        try {
            $reportId = $reports->run($workspace);
        } catch (ReportQuotaExhausted $error) {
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
