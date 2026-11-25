<?php

declare(strict_types=1);

namespace App\Modules\Ingestion\Application;

interface SourceAdapter
{
    /** Read from the beginning when $continuation is null. */
    public function fetch(?string $continuation): SourceBatch;
}
