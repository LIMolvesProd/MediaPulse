<?php

declare(strict_types=1);

namespace App\Console\Commands;

use App\Modules\Reporting\Application\GenerateReportJob;
use Illuminate\Console\Command;
use Illuminate\Support\Facades\Bus;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Str;

final class GenerateReportCommand extends Command
{
    protected $signature = 'reports:generate {workspace : Workspace ID}';

    protected $description = 'Queue a summary of the workspace mentions';

    public function handle(): int
    {
        $workspace = filter_var($this->argument('workspace'), FILTER_VALIDATE_INT, ['options' => ['min_range' => 1]]);
        if ($workspace === false || ! DB::table('workspaces')->where('id', $workspace)->exists()) {
            $this->error('Provide an existing workspace ID.');

            return self::FAILURE;
        }

        $reportId = Str::uuid()->toString();
        Bus::dispatch(new GenerateReportJob($reportId, $workspace));

        $this->info("Queued report {$reportId}.");

        return self::SUCCESS;
    }
}
