<?php

declare(strict_types=1);

namespace App\Modules\Search\Application;

use App\Modules\Search\Infrastructure\ElasticsearchMentionIndex;
use DateTimeImmutable;
use DateTimeZone;

final readonly class SearchMentions
{
    public function __construct(private ElasticsearchMentionIndex $index) {}

    /**
     * @param  array{q?: string|null, source?: string|null, from?: string|null, to?: string|null, topic?: int|string|null}  $filters
     * @return list<array<string, mixed>>
     */
    public function run(int $workspaceId, array $filters): array
    {
        $filter = [['term' => ['workspace_id' => $workspaceId]]];
        if (($filters['source'] ?? null) !== null) {
            $filter[] = ['term' => ['source_key' => $filters['source']]];
        }
        if (($filters['topic'] ?? null) !== null) {
            $filter[] = ['term' => ['topic_ids' => (int) $filters['topic']]];
        }

        $period = $this->period($filters['from'] ?? null, $filters['to'] ?? null);
        if ($period !== []) {
            $filter[] = ['range' => ['published_at' => $period]];
        }

        $query = ['filter' => $filter];
        if (($filters['q'] ?? null) !== null) {
            $query['must'] = [['match' => ['text' => ['query' => $filters['q'], 'operator' => 'and']]]];
        }

        return $this->index->search([
            'size' => 50,
            'track_total_hits' => false,
            'query' => ['bool' => $query],
            'sort' => [['published_at' => 'desc'], ['id' => 'desc']],
        ]);
    }

    /** @return array<string, string> */
    private function period(?string $from, ?string $to): array
    {
        $range = [];
        if ($from !== null) {
            $range['gte'] = $from.'T00:00:00Z';
        }
        if ($to !== null) {
            $range['lt'] = (new DateTimeImmutable($to, new DateTimeZone('UTC')))->modify('+1 day')->format('Y-m-d').'T00:00:00Z';
        }

        return $range;
    }
}
