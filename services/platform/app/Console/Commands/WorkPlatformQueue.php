<?php

declare(strict_types=1);

namespace App\Console\Commands;

use App\Modules\Messaging\Application\PlatformJobQueues;
use App\Modules\Messaging\Infrastructure\ConfirmedRabbitQueue;
use Illuminate\Console\Command;
use Illuminate\Support\Facades\Queue;
use RuntimeException;

final class WorkPlatformQueue extends Command
{
    protected $signature = 'jobs:work {lane : light or heavy}';

    protected $description = 'Process Platform reports with priority for daily reports on the light worker';

    public function handle(): int
    {
        $lane = $this->argument('lane');
        if (! in_array($lane, [PlatformJobQueues::LIGHT, PlatformJobQueues::HEAVY], true)) {
            $this->error('Choose the light or heavy lane.');

            return self::FAILURE;
        }

        $queue = Queue::connection('rabbitmq');
        if (! $queue instanceof ConfirmedRabbitQueue) {
            throw new RuntimeException('The Platform RabbitMQ driver is required.');
        }

        $light = $lane === PlatformJobQueues::LIGHT;
        $lanes = $light ? [PlatformJobQueues::LIGHT, PlatformJobQueues::HEAVY] : [PlatformJobQueues::HEAVY];
        $names = array_map(PlatformJobQueues::name(...), $lanes);
        foreach ($names as $name) {
            $queue->preparePlatformQueue($name);
        }

        $options = [
            'connection' => 'rabbitmq',
            '--queue' => implode(',', $names),
            '--tries' => 3,
            '--timeout' => 120,
        ];

        // Poll in priority order before each job so light never reserves a backlog of full reports.
        return $light
            ? $this->call('queue:work', $options + ['--sleep' => 0.1])
            : $this->call('rabbitmq:consume', $options + ['--prefetch-count' => 1, '--sleep' => 1]);
    }
}
