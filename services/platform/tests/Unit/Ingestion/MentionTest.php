<?php

declare(strict_types=1);

namespace Tests\Unit\Ingestion;

use App\Modules\Ingestion\Domain\Mention;
use App\Modules\Ingestion\Domain\MentionVersionConflict;
use InvalidArgumentException;
use PHPUnit\Framework\Attributes\DataProvider;
use PHPUnit\Framework\TestCase;

final class MentionTest extends TestCase
{
    public function test_the_newer_version_replaces_the_previous_mention(): void
    {
        $original = new Mention(1, 'paged', 'post-42', 1, '2026-11-24T12:00:00+03:00', 'Original text');
        $edited = new Mention(1, 'paged', 'post-42', 2, '2026-11-24T09:00:00Z', 'Edited text');

        self::assertSame($edited, $edited->resolveAgainst($original));
        self::assertSame(1, $original->version);
        self::assertSame('Original text', $original->text);
    }

    public function test_control_deliveries_produce_four_distinct_mentions(): void
    {
        $path = dirname(__DIR__, 5).'/contracts/examples/mention-scenarios.json';
        $json = file_get_contents($path);
        self::assertNotFalse($json);
        $fixture = json_decode($json, true, flags: JSON_THROW_ON_ERROR);
        $stored = [];
        $conflicts = 0;

        foreach ($fixture['deliveries'] as $delivery) {
            $mention = new Mention(
                $delivery['workspace_id'],
                $delivery['source_key'],
                $delivery['external_id'],
                $delivery['version'],
                $delivery['published_at'],
                $delivery['text'],
            );
            $key = json_encode($mention->key(), JSON_THROW_ON_ERROR);

            try {
                $stored[$key] = $mention->resolveAgainst($stored[$key] ?? null);
            } catch (MentionVersionConflict) {
                $conflicts++;
            }
        }

        self::assertSame($fixture['expected_conflicts'], $conflicts);
        self::assertCount(4, $stored);
        self::assertSame($fixture['expected'], array_values(array_map(
            static fn (Mention $mention): array => [
                'key' => $mention->key(),
                'version' => $mention->version,
                'published_at' => $mention->publishedAt->format('Y-m-d\TH:i:s.u\Z'),
                'text' => $mention->text,
            ],
            $stored,
        )));
    }

    public function test_an_equivalent_repeat_and_a_stale_delivery_keep_the_existing_record(): void
    {
        $stored = new Mention(1, 'paged', 'post-42', 2, '2026-11-24T09:00:00.25Z', 'Edited');
        $repeat = new Mention(1, 'paged', 'post-42', 2, '2026-11-24T12:00:00.250000+03:00', 'Edited');
        $stale = new Mention(1, 'paged', 'post-42', 1, '2026-11-24T09:00:00Z', 'Original');

        self::assertSame('UTC', $stored->publishedAt->getTimezone()->getName());
        self::assertSame($stored, $repeat->resolveAgainst($stored));
        self::assertSame($stored, $stale->resolveAgainst($stored));
    }

    public function test_different_times_at_the_same_version_conflict(): void
    {
        $stored = new Mention(1, 'paged', 'post-42', 2, '2026-11-24T09:00:00Z', 'Edited');
        $incoming = new Mention(1, 'paged', 'post-42', 2, '2026-11-24T09:01:00Z', 'Edited');

        $this->expectException(MentionVersionConflict::class);
        $incoming->resolveAgainst($stored);
    }

    public function test_a_mention_cannot_replace_a_different_identity(): void
    {
        $stored = new Mention(1, 'paged', 'post-42', 1, '2026-11-24T09:00:00Z', 'Original');
        $incoming = new Mention(2, 'paged', 'post-42', 2, '2026-11-24T09:00:00Z', 'Edited');

        $this->expectException(InvalidArgumentException::class);
        $incoming->resolveAgainst($stored);
    }

    public function test_version_must_be_positive(): void
    {
        $this->expectException(InvalidArgumentException::class);

        new Mention(1, 'paged', 'post-42', 0, '2026-11-24T09:00:00Z', 'Original');
    }

    #[DataProvider('invalidPublicationTimes')]
    public function test_publication_time_must_be_an_explicit_valid_timestamp(string $publishedAt): void
    {
        $this->expectException(InvalidArgumentException::class);

        new Mention(1, 'paged', 'post-42', 1, $publishedAt, 'Original');
    }

    /** @return array<string, array{string}> */
    public static function invalidPublicationTimes(): array
    {
        return [
            'missing timezone' => ['2026-11-24T09:00:00'],
            'invalid calendar date' => ['2026-02-30T09:00:00Z'],
            'invalid offset' => ['2026-11-24T09:00:00+02:60'],
            'sub-microsecond precision' => ['2026-11-24T09:00:00.1234567Z'],
        ];
    }
}
