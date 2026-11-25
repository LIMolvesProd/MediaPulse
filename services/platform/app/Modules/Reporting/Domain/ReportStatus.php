<?php

declare(strict_types=1);

namespace App\Modules\Reporting\Domain;

enum ReportStatus: string
{
    case Queued = 'queued';
    case Running = 'running';
    case Ready = 'ready';
    case Failed = 'failed';
}
