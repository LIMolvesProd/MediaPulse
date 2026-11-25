<?php

declare(strict_types=1);

namespace App\Modules\Ingestion\Application;

use App\Modules\Ingestion\Domain\Mention;
use InvalidArgumentException;

final readonly class ImportMentions
{
    public function __construct(private MentionStore $store) {}

    public function run(
        SourceAdapter $source,
        int $workspaceId,
        string $sourceKey,
        ?string $continuation = null,
    ): ImportResult {
        $batch = $source->fetch($continuation);

        return $this->processBatch($workspaceId, $sourceKey, $batch);
    }

    public function processBatch(int $workspaceId, string $sourceKey, SourceBatch $batch): ImportResult
    {
        $mentions = [];

        foreach ($batch->publications as $index => $publication) {
            try {
                $mentions[] = $this->toMention($workspaceId, $sourceKey, $publication);
            } catch (InvalidArgumentException $error) {
                throw new InvalidArgumentException(
                    sprintf('Publication %d: %s', $index + 1, $error->getMessage()),
                    previous: $error,
                );
            }
        }

        if ($mentions !== []) {
            $this->store->saveBatch($mentions);
        }

        return new ImportResult(count($mentions), $batch->nextContinuation);
    }

    private function toMention(int $workspaceId, string $sourceKey, mixed $publication): Mention
    {
        if (! is_array($publication)) {
            throw new InvalidArgumentException('Expected a publication object.');
        }

        $externalId = $publication['external_id'] ?? null;
        $version = $publication['version'] ?? null;
        $publishedAt = $publication['published_at'] ?? null;
        $text = $publication['text'] ?? null;

        if (! is_string($externalId) || ! is_string($publishedAt) || ! is_string($text)) {
            throw new InvalidArgumentException('Expected external_id, published_at and text to be strings.');
        }

        if (! is_int($version)) {
            throw new InvalidArgumentException('Expected version to be an integer.');
        }

        return new Mention($workspaceId, $sourceKey, $externalId, $version, $publishedAt, $text);
    }
}
