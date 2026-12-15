<?php

declare(strict_types=1);

namespace App\Console\Commands;

use App\Modules\Reporting\Application\DailyMentionTotals;
use Illuminate\Console\Command;

final class RefreshDailyMentionTotals extends Command
{
    protected $signature = 'reports:refresh-daily-totals';

    protected $description = 'Refresh daily mention totals for completed UTC days';

    public function handle(DailyMentionTotals $totals): int
    {
        $this->info('Finished daily totals: '.$totals->refresh());

        return self::SUCCESS;
    }
}
