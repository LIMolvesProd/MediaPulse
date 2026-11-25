<?php

declare(strict_types=1);

namespace Tests\Unit\Ingestion;

use App\Modules\Ingestion\Application\ImportMentions;
use App\Modules\Ingestion\Application\MentionStore;
use App\Modules\Ingestion\Application\SourceAdapter;
use App\Modules\Ingestion\Application\SourceBatch;
use App\Modules\Ingestion\Domain\Mention;
use InvalidArgumentException;
use PHPUnit\Framework\Attributes\DataProvider;
use PHPUnit\Framework\TestCase;
use RuntimeException;

final class ImportMentionsTest extends TestCase
{
    public function test_it_turns_a_source_publication_into_a_mention_and_passes_it_to_storage(): void
    {
        $source = $this->createMock(SourceAdapter::class);
        $source->expects($this->once())->method('fetch')->with(null)->willReturn(new SourceBatch([
            self::publication('post-42'),
        ], null));

        $store = $this->createMock(MentionStore::class);
        $store->expects($this->once())->method('saveBatch')->with(self::callback(
            static function (array $mentions): bool {
                self::assertCount(1, $mentions);
                self::assertInstanceOf(Mention::class, $mentions[0]);
                self::assertSame([1, 'paged', 'post-42'], $mentions[0]->key());
                self::assertSame(2, $mentions[0]->version);
                self::assertSame('2026-11-24T09:00:00+00:00', $mentions[0]->publishedAt->format(DATE_ATOM));
                self::assertSame('Edited text', $mentions[0]->text);

                return true;
            },
        ));

        $result = (new ImportMentions($store))->run($source, 1, 'paged');

        self::assertSame(1, $result->submittedCount);
        self::assertNull($result->nextContinuation);
    }

    public function test_it_passes_an_opaque_continuation_to_the_next_read(): void
    {
        $requests = [];
        $source = $this->createMock(SourceAdapter::class);
        $source->expects($this->exactly(2))->method('fetch')->willReturnCallback(
            static function (?string $continuation) use (&$requests): SourceBatch {
                $requests[] = $continuation;

                return match ($continuation) {
                    null => new SourceBatch([self::publication('post-42')], 'token/next=='),
                    'token/next==' => new SourceBatch([self::publication('post-43'), self::publication('post-44')], null),
                    default => throw new RuntimeException('Unexpected continuation.'),
                };
            },
        );

        $saved = [];
        $store = $this->createMock(MentionStore::class);
        $store->expects($this->exactly(2))->method('saveBatch')->willReturnCallback(
            static function (array $mentions) use (&$saved): void {
                $saved[] = array_map(static fn (Mention $mention): string => $mention->externalId, $mentions);
            },
        );
        $import = new ImportMentions($store);

        $first = $import->run($source, 1, 'cursor');
        $second = $import->run($source, 1, 'cursor', $first->nextContinuation);

        self::assertSame('token/next==', $first->nextContinuation);
        self::assertSame([null, 'token/next=='], $requests);
        self::assertSame([['post-42'], ['post-43', 'post-44']], $saved);
        self::assertSame(2, $second->submittedCount);
        self::assertNull($second->nextContinuation);
    }

    public function test_a_direct_batch_uses_workspace_and_source_from_the_caller(): void
    {
        $publication = self::publication('post-7') + [
            'workspace_id' => 99,
            'source_key' => 'untrusted',
        ];
        $store = $this->createMock(MentionStore::class);
        $store->expects($this->once())->method('saveBatch')->with(self::callback(
            static fn (array $mentions): bool => count($mentions) === 1
                && $mentions[0]->key() === [2, 'webhook', 'post-7'],
        ));

        $result = (new ImportMentions($store))->processBatch(2, 'webhook', new SourceBatch([$publication], null));

        self::assertSame(1, $result->submittedCount);
    }

    public function test_an_empty_batch_keeps_the_continuation_and_does_not_call_storage(): void
    {
        $source = $this->createMock(SourceAdapter::class);
        $source->expects($this->once())->method('fetch')->with(null)->willReturn(new SourceBatch([], 'next'));
        $store = $this->createMock(MentionStore::class);
        $store->expects($this->never())->method('saveBatch');

        $result = (new ImportMentions($store))->run($source, 1, 'paged');

        self::assertSame(0, $result->submittedCount);
        self::assertSame('next', $result->nextContinuation);
    }

    #[DataProvider('invalidPublications')]
    public function test_it_rejects_the_whole_batch_and_reports_the_invalid_position(mixed $invalid, string $message): void
    {
        $source = $this->createMock(SourceAdapter::class);
        $source->expects($this->once())->method('fetch')->with(null)->willReturn(new SourceBatch([
            self::publication('post-42'),
            $invalid,
        ], 'next'));
        $store = $this->createMock(MentionStore::class);
        $store->expects($this->never())->method('saveBatch');

        $this->expectException(InvalidArgumentException::class);
        $this->expectExceptionMessage('Publication 2: '.$message);

        (new ImportMentions($store))->run($source, 1, 'paged');
    }

    /** @return array<string, array{mixed, string}> */
    public static function invalidPublications(): array
    {
        $valid = self::publication('post-43');

        return [
            'not an object' => ['post-43', 'Expected a publication object.'],
            'numeric external ID' => [['external_id' => 43] + $valid, 'Expected external_id, published_at and text to be strings.'],
            'numeric publication time' => [['published_at' => 123] + $valid, 'Expected external_id, published_at and text to be strings.'],
            'numeric text' => [['text' => 123] + $valid, 'Expected external_id, published_at and text to be strings.'],
            'string version' => [['version' => '2'] + $valid, 'Expected version to be an integer.'],
            'invalid timestamp' => [['published_at' => '2026-11-24T12:00:00'] + $valid, 'Publication time must be RFC 3339'],
        ];
    }

    public function test_a_source_failure_is_propagated_without_calling_storage(): void
    {
        $failure = new RuntimeException('Source unavailable.');
        $source = $this->createMock(SourceAdapter::class);
        $source->expects($this->once())->method('fetch')->with(null)->willThrowException($failure);
        $store = $this->createMock(MentionStore::class);
        $store->expects($this->never())->method('saveBatch');

        $this->expectExceptionObject($failure);

        (new ImportMentions($store))->run($source, 1, 'paged');
    }

    public function test_a_storage_failure_is_propagated_instead_of_returning_a_continuation(): void
    {
        $failure = new RuntimeException('Storage unavailable.');
        $source = $this->createMock(SourceAdapter::class);
        $source->expects($this->once())->method('fetch')->with(null)->willReturn(
            new SourceBatch([self::publication('post-42')], 'next'),
        );
        $store = $this->createMock(MentionStore::class);
        $store->expects($this->once())->method('saveBatch')->willThrowException($failure);

        $this->expectExceptionObject($failure);

        (new ImportMentions($store))->run($source, 1, 'paged');
    }

    /** @return array{external_id: string, version: int, published_at: string, text: string} */
    private static function publication(string $id): array
    {
        return [
            'external_id' => $id,
            'version' => 2,
            'published_at' => '2026-11-24T12:00:00+03:00',
            'text' => 'Edited text',
        ];
    }
}
