<?php

declare(strict_types=1);

namespace App\Modules\Reporting\Domain;

enum ReportPeriod: string
{
    case All = 'all';
    case Daily = 'daily';
    case Range = 'range';
}
