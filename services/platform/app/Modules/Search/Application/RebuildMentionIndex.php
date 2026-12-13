<?php

declare(strict_types=1);

namespace App\Modules\Search\Application;

use App\Modules\Search\Infrastructure\ElasticsearchMentionIndex;
use DateTimeImmutable;
use DateTimeZone;
use Illuminate\Support\Collection;
use Illuminate\Support\Facades\Cache;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Str;
use RuntimeException;
use stdClass;
use Throwable;

final readonly class RebuildMentionIndex
{
    public function __construct(private ElasticsearchMentionIndex $index) {}

    public function run(): int
    {
        $count = Cache::lock('mention-search-reindex', 3600)->get($this->rebuild(...));
        if ($count === false) {
            throw new RuntimeException('A mention reindex is already running.');
        }

        return $count;
    }

    private function rebuild(): int
    {
        $index = $this->index->create();
        $count = 0;

        try {
            DB::table('mentions')->chunkById(1000, function (Collection $rows) use ($index, &$count): void {
                $this->index->add($index, $this->documents($rows));
                $count += $rows->count();
            });

            $oldAliases = $this->index->activeAliases();
        } catch (Throwable $error) {
            rescue(fn () => $this->index->delete($index));

            throw $error;
        }

        $this->index->publish($index, $oldAliases);
        $oldIndices = array_unique(array_merge(...array_values($oldAliases)));
        foreach ($oldIndices as $oldIndex) {
            rescue(fn () => $this->index->delete($oldIndex));
        }

        return $count;
    }

    /**
     * @param  Collection<int, stdClass>  $mentions
     * @return list<array{id: int, workspace_id: int, source_key: string, external_id: string, published_at: string, text: string, topic_ids: list<int>}>
     */
    private function documents(Collection $mentions): array
    {
        $topics = DB::table('monitoring_topics')->whereIn('workspace_id', $mentions->pluck('workspace_id')->unique())
            ->get()->map(static fn (stdClass $topic): array => [
                'id' => (int) $topic->id,
                'workspace_id' => (int) $topic->workspace_id,
                'keywords' => json_decode((string) $topic->keywords, true, flags: JSON_THROW_ON_ERROR),
            ])->groupBy('workspace_id');

        $utc = new DateTimeZone('UTC');

        return $mentions->map(static function (stdClass $mention) use ($topics, $utc): array {
            $workspaceId = (int) $mention->workspace_id;
            $text = (string) $mention->text;
            $matchedTopics = $topics->get($workspaceId, collect())
                ->filter(static fn (array $topic): bool => Str::contains($text, $topic['keywords'], ignoreCase: true))
                ->pluck('id')->values()->all();

            return [
                'id' => (int) $mention->id,
                'workspace_id' => $workspaceId,
                'source_key' => (string) $mention->source_key,
                'external_id' => (string) $mention->external_id,
                'published_at' => (new DateTimeImmutable((string) $mention->published_at, $utc))
                    ->setTimezone($utc)->format('Y-m-d\TH:i:s.v\Z'),
                'text' => $text,
                'topic_ids' => $matchedTopics,
            ];
        })->values()->all();
    }
}
