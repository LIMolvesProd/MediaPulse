<?php

declare(strict_types=1);

namespace App\Modules\Ingestion\Application;

final readonly class SourceBatch
{
    /**
     * The adapter maps each publication to external_id, version, published_at and text.
     * A null continuation marks the end of the source.
     *
     * @param  list<mixed>  $publications  Unvalidated publications.
     */
    public function __construct(
        public array $publications,
        public ?string $nextContinuation,
    ) {}
}
