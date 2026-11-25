<?php

declare(strict_types=1);

namespace App\Console\Commands;

use App\Modules\Ingestion\Domain\MentionVersionConflict;
use App\Modules\Ingestion\Infrastructure\SimulatorSourceAdapter;
use App\Modules\Ingestion\Infrastructure\SyncMentions;
use Illuminate\Console\Command;
use Illuminate\Http\Client\ConnectionException;
use InvalidArgumentException;
use RuntimeException;

final class SyncMentionsCommand extends Command
{
    protected $signature = 'mentions:sync {workspace : Workspace ID} {source : paged or cursor}';

    protected $description = 'Import mentions from a simulator source';

    public function handle(SyncMentions $sync): int
    {
        $workspace = filter_var($this->argument('workspace'), FILTER_VALIDATE_INT, ['options' => ['min_range' => 1]]);
        $baseUrl = config('ingestion.simulator_url');
        if ($workspace === false || ! is_string($baseUrl) || $baseUrl === '') {
            $this->error('Provide a positive workspace ID and configure SOURCE_SIMULATOR_URL.');

            return self::FAILURE;
        }

        try {
            $sourceKey = (string) $this->argument('source');
            $count = $sync->run($workspace, $sourceKey, new SimulatorSourceAdapter($baseUrl, $sourceKey));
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
