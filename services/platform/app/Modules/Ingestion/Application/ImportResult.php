<?php

declare(strict_types=1);

namespace App\Modules\Ingestion\Application;

final readonly class ImportResult
{
    public function __construct(
        public int $submittedCount,
        public ?string $nextContinuation,
    ) {}
}
