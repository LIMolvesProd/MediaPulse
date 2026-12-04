<?php

declare(strict_types=1);

namespace App\Console\Commands;

use App\Modules\Ingestion\Application\SyncMentionsJob;
use App\Modules\Ingestion\Domain\MentionVersionConflict;
use App\Modules\Ingestion\Infrastructure\SyncMentions;
use App\Modules\Messaging\Application\JobOutbox;
use Illuminate\Console\Command;
use Illuminate\Http\Client\ConnectionException;
use Illuminate\Support\Facades\DB;
use InvalidArgumentException;
use RuntimeException;

final class SyncMentionsCommand extends Command
{
    protected $signature = 'mentions:sync {workspace : Workspace ID} {source : paged or cursor} {--now : Run in this process}';

    protected $description = 'Import mentions from a simulator source';

    public function handle(SyncMentions $sync, JobOutbox $outbox): int
    {
        $workspace = filter_var($this->argument('workspace'), FILTER_VALIDATE_INT, ['options' => ['min_range' => 1]]);
        $sourceKey = (string) $this->argument('source');
        if ($workspace === false || ! DB::table('workspaces')->where('id', $workspace)->exists()
            || ! in_array($sourceKey, ['paged', 'cursor'], true)) {
            $this->error('Provide an existing workspace ID and a source of paged or cursor.');

            return self::FAILURE;
        }

        if (! $this->option('now')) {
            $outbox->sync($workspace, $sourceKey);
            $this->info('Queued mention synchronization.');

            return self::SUCCESS;
        }

        try {
            $count = (new SyncMentionsJob($workspace, $sourceKey))->handle($sync);
        } catch (ConnectionException) {
            $this->error('Could not connect to the simulator.');

            return self::FAILURE;
        } catch (MentionVersionConflict|InvalidArgumentException|RuntimeException $error) {
            $this->error($error->getMessage());

            return self::FAILURE;
        }

        $this->info("Submitted {$count} mentions.");

        return self::SUCCESS;
    }
}
