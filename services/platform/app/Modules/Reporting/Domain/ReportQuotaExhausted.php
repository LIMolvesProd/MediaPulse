<?php

declare(strict_types=1);

namespace App\Modules\Reporting\Domain;

use RuntimeException;

final class ReportQuotaExhausted extends RuntimeException {}
