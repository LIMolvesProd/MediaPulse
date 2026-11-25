<?php

declare(strict_types=1);

namespace App\Modules\Ingestion\Application;

use App\Modules\Ingestion\Infrastructure\SimulatorSourceAdapter;
use App\Modules\Ingestion\Infrastructure\SyncMentions;
use Illuminate\Contracts\Queue\ShouldQueue;
use Illuminate\Foundation\Queue\Queueable;
use InvalidArgumentException;

final class SyncMentionsJob implements ShouldQueue
{
    use Queueable;

    public function __construct(public readonly int $workspaceId, public readonly string $sourceKey)
    {
        $this->onConnection('rabbitmq');
    }

    public function handle(SyncMentions $sync): int
    {
        $baseUrl = config('ingestion.simulator_url');
        if (! is_string($baseUrl) || $baseUrl === '') {
            throw new InvalidArgumentException('Configure SOURCE_SIMULATOR_URL on the worker.');
        }

        return $sync->run($this->workspaceId, $this->sourceKey, new SimulatorSourceAdapter($baseUrl, $this->sourceKey));
    }
}
