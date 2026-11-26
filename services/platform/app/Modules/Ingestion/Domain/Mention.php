<?php

declare(strict_types=1);

namespace App\Modules\Ingestion\Domain;

use DateTimeImmutable;
use DateTimeZone;
use InvalidArgumentException;

final readonly class Mention
{
    private const TIMESTAMP_PATTERN = '/\A[0-9]{4}-(?:0[1-9]|1[0-2])-(?:0[1-9]|[12][0-9]|3[01])T(?:[01][0-9]|2[0-3]):[0-5][0-9]:[0-5][0-9](?:\.[0-9]{1,6})?(?:Z|[+-](?:[01][0-9]|2[0-3]):[0-5][0-9])\z/';

    public DateTimeImmutable $publishedAt;

    public function __construct(
        public int $workspaceId,
        public string $sourceKey,
        public string $externalId,
        public int $version,
        string $publishedAt,
        public string $text,
    ) {
        if ($workspaceId < 1 || $sourceKey === '' || $externalId === '') {
            throw new InvalidArgumentException('A mention needs a workspace, a source and an external ID.');
        }

        if ($version < 1 || $text === '') {
            throw new InvalidArgumentException('A mention needs a positive version and non-empty text.');
        }

        $this->publishedAt = self::parsePublishedAt($publishedAt);
    }

    /** @return array{int, string, string} */
    public function key(): array
    {
        return [$this->workspaceId, $this->sourceKey, $this->externalId];
    }

    public function resolveAgainst(?self $stored): self
    {
        if ($stored === null) {
            return $this;
        }

        if ($this->key() !== $stored->key()) {
            throw new InvalidArgumentException('Cannot compare mentions with different keys.');
        }

        if ($this->version > $stored->version) {
            return $this;
        }

        if ($this->version === $stored->version
            && ($this->publishedAt != $stored->publishedAt || $this->text !== $stored->text)) {
            throw new MentionVersionConflict('The same mention version has different content.');
        }

        return $stored;
    }

    private static function parsePublishedAt(string $value): DateTimeImmutable
    {
        if (preg_match(self::TIMESTAMP_PATTERN, $value) !== 1) {
            throw new InvalidArgumentException('Publication time must be RFC 3339 with an explicit time zone and up to six fractional digits.');
        }

        $format = str_contains($value, '.') ? '!Y-m-d\TH:i:s.uP' : '!Y-m-d\TH:i:sP';
        $timestamp = DateTimeImmutable::createFromFormat($format, $value);

        if ($timestamp === false || DateTimeImmutable::getLastErrors() !== false) {
            throw new InvalidArgumentException('Publication time must be a valid calendar timestamp.');
        }

        return $timestamp->setTimezone(new DateTimeZone('UTC'));
    }
}
