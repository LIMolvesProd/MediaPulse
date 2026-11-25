<?php

declare(strict_types=1);

namespace App\Modules\Ingestion\Application;

use App\Modules\Ingestion\Domain\Mention;

interface MentionStore
{
    /**
     * Apply the batch atomically and throw if it cannot be saved.
     *
     * @param  non-empty-list<Mention>  $mentions
     */
    public function saveBatch(array $mentions): void;
}
