<?php

declare(strict_types=1);

namespace App\Modules\Search\Infrastructure;

use Illuminate\Http\Client\PendingRequest;
use Illuminate\Support\Facades\Http;
use Illuminate\Support\Str;
use RuntimeException;

final class ElasticsearchMentionIndex
{
    private const READ_ALIAS = 'platform-mentions';

    private const WRITE_ALIAS = 'platform-mentions-write';

    public function create(): string
    {
        $index = self::READ_ALIAS.'-'.Str::uuid()->toString();
        $this->client()->put($index, [
            'settings' => ['number_of_shards' => 1, 'number_of_replicas' => 0],
            'mappings' => [
                'dynamic' => 'strict',
                'properties' => [
                    'id' => ['type' => 'long'],
                    'workspace_id' => ['type' => 'long'],
                    'source_key' => ['type' => 'keyword'],
                    'external_id' => ['type' => 'keyword'],
                    'published_at' => ['type' => 'date'],
                    'text' => ['type' => 'text'],
                    'topic_ids' => ['type' => 'long'],
                ],
            ],
        ])->throw();

        return $index;
    }

    /** @param list<array{id: int, workspace_id: int, source_key: string, external_id: string, published_at: string, text: string, topic_ids: list<int>}> $documents */
    public function add(string $index, array $documents): void
    {
        $lines = [];
        foreach ($documents as $document) {
            $lines[] = json_encode(['index' => ['_id' => (string) $document['id']]], JSON_THROW_ON_ERROR);
            $lines[] = json_encode($document, JSON_THROW_ON_ERROR);
        }

        $result = $this->client()->withBody(implode("\n", $lines)."\n", 'application/x-ndjson')
            ->post("{$index}/_bulk")->throw();
        if ($result->json('errors') !== false) {
            throw new RuntimeException('Elasticsearch rejected one or more mention documents.');
        }
    }

    /** @return array<string, list<string>> */
    public function activeAliases(): array
    {
        return [
            self::READ_ALIAS => $this->indicesForAlias(self::READ_ALIAS),
            self::WRITE_ALIAS => $this->indicesForAlias(self::WRITE_ALIAS),
        ];
    }

    /** @return list<string> */
    private function indicesForAlias(string $alias): array
    {
        $response = $this->client()->get('_alias/'.$alias);
        if ($response->notFound()) {
            return [];
        }

        $indices = $response->throw()->json();
        if (! is_array($indices)) {
            throw new RuntimeException('Elasticsearch returned an invalid alias response.');
        }

        return array_keys($indices);
    }

    /** @param array<string, list<string>> $oldAliases */
    public function publish(string $index, array $oldAliases): void
    {
        $this->client()->send('POST', "{$index}/_refresh")->throw();

        $actions = [];
        foreach ($oldAliases as $alias => $indices) {
            foreach ($indices as $old) {
                $actions[] = ['remove' => ['index' => $old, 'alias' => $alias, 'must_exist' => true]];
            }
        }
        $actions[] = ['add' => ['index' => $index, 'alias' => self::READ_ALIAS, 'is_write_index' => false]];
        $actions[] = ['add' => ['index' => $index, 'alias' => self::WRITE_ALIAS, 'is_write_index' => true]];

        $response = $this->client()->post('_aliases', ['actions' => $actions])->throw();
        if ($response->json('acknowledged') !== true || $response->json('errors') === true) {
            throw new RuntimeException('Elasticsearch did not confirm the mention alias change.');
        }
    }

    public function delete(string $index): void
    {
        if (! str_starts_with($index, self::READ_ALIAS.'-')) {
            return;
        }

        $response = $this->client()->delete($index);
        if (! $response->notFound()) {
            $response->throw();
        }
    }

    /**
     * @param  array<string, mixed>  $query
     * @return list<array<string, mixed>>
     */
    public function search(array $query): array
    {
        $hits = $this->client()->post(self::READ_ALIAS.'/_search', $query)->throw()->json('hits.hits');
        if (! is_array($hits)) {
            throw new RuntimeException('Elasticsearch returned an invalid search response.');
        }

        return array_column($hits, '_source');
    }

    private function client(): PendingRequest
    {
        return Http::baseUrl((string) config('search.elasticsearch_url'))->acceptJson()->timeout(15);
    }
}
