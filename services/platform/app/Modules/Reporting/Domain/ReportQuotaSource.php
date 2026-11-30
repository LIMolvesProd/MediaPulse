<?php

declare(strict_types=1);

namespace App\Modules\Reporting\Domain;

enum ReportQuotaSource: string
{
    case Free = 'free';
    case Paid = 'paid';
}
