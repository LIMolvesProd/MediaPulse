<?php

declare(strict_types=1);

namespace App\Modules\Ingestion\Infrastructure;

use App\Modules\Ingestion\Application\MentionStore;
use App\Modules\Ingestion\Domain\Mention;
use App\Modules\Reporting\Application\DailyMentionTotals;
use DateTimeImmutable;
use DateTimeZone;
use Illuminate\Support\Facades\DB;
use InvalidArgumentException;
use RuntimeException;

final class DatabaseMentionStore implements MentionStore
{
    public function __construct(private readonly DailyMentionTotals $dailyTotals) {}

    /** @param non-empty-list<Mention> $mentions */
    public function saveBatch(array $mentions): void
    {
        $workspaceId = $mentions[0]->workspaceId;

        DB::transaction(function () use ($mentions, $workspaceId): void {
            if (DB::table('workspaces')->where('id', $workspaceId)->lockForUpdate()->first() === null) {
                throw new RuntimeException('The workspace does not exist.');
            }

            $changedDays = [];
            foreach ($mentions as $mention) {
                if ($mention->workspaceId !== $workspaceId) {
                    throw new InvalidArgumentException('A batch must belong to one workspace.');
                }

                array_push($changedDays, ...$this->saveMention($mention));
            }
            $this->dailyTotals->markChanged($workspaceId, $changedDays);
        });
    }

    /** @return list<string> */
    private function saveMention(Mention $mention): array
    {
        $key = [
            'workspace_id' => $mention->workspaceId,
            'source_key' => $mention->sourceKey,
            'external_id' => $mention->externalId,
        ];
        $row = DB::table('mentions')->where($key)->first();
        $stored = $row === null ? null : new Mention(
            $mention->workspaceId,
            $mention->sourceKey,
            $mention->externalId,
            (int) $row->version,
            (new DateTimeImmutable((string) $row->published_at, new DateTimeZone('UTC')))->format('Y-m-d\TH:i:s.uP'),
            (string) $row->text,
        );

        if ($mention->resolveAgainst($stored) !== $mention) {
            return [];
        }

        DB::table('mentions')->updateOrInsert($key, [
            'version' => $mention->version,
            'published_at' => $mention->publishedAt->format('Y-m-d H:i:s.uP'),
            'text' => $mention->text,
        ]);

        $day = $mention->publishedAt->format('Y-m-d');
        $previousDay = $stored?->publishedAt->format('Y-m-d');
        if ($previousDay === $day) {
            return [];
        }

        return $previousDay === null ? [$day] : [$previousDay, $day];
    }
}
