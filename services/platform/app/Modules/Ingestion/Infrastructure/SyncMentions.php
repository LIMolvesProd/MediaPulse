<?php

declare(strict_types=1);

namespace App\Modules\Ingestion\Infrastructure;

use App\Modules\Ingestion\Application\ImportMentions;
use App\Modules\Ingestion\Application\SourceAdapter;
use Illuminate\Support\Facades\DB;
use RuntimeException;

final readonly class SyncMentions
{
    public function __construct(private ImportMentions $import) {}

    public function run(int $workspaceId, string $sourceKey, SourceAdapter $source): int
    {
        if (! DB::table('workspaces')->where('id', $workspaceId)->exists()) {
            throw new RuntimeException('The workspace does not exist.');
        }

        $key = ['workspace_id' => $workspaceId, 'source_key' => $sourceKey];
        $checkpoint = DB::table('mention_checkpoints')->where($key)->first();
        $revision = (int) ($checkpoint->revision ?? 0);
        $continuation = $checkpoint->continuation ?? null;
        $seen = [];
        $count = 0;

        do {
            if ($continuation !== null) {
                $seen[$continuation] = true;
            }
            $batch = $source->fetch($continuation);
            $continuation = $batch->nextContinuation;
            if ($continuation !== null && isset($seen[$continuation])) {
                throw new RuntimeException('The source returned a repeated continuation.');
            }

            $count += DB::transaction(function () use ($key, $workspaceId, $sourceKey, $revision, $batch): int {
                if (DB::table('workspaces')->where('id', $workspaceId)->lockForUpdate()->first() === null) {
                    throw new RuntimeException('The workspace does not exist.');
                }

                $currentRevision = DB::table('mention_checkpoints')->where($key)->value('revision');
                if ((int) $currentRevision !== $revision) {
                    throw new RuntimeException('Another sync moved this checkpoint. Run the sync again.');
                }

                $result = $this->import->processBatch($workspaceId, $sourceKey, $batch);
                DB::table('mention_checkpoints')->updateOrInsert($key, [
                    'continuation' => $result->nextContinuation,
                    'revision' => $revision + 1,
                ]);

                return $result->submittedCount;
            });
            $revision++;
        } while ($continuation !== null);

        return $count;
    }
}
