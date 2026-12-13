<?php

declare(strict_types=1);

namespace App\Modules\Messaging\Infrastructure;

use Illuminate\Contracts\Queue\Job;
use Illuminate\Queue\WorkerOptions;
use LogicException;
use VladimirYuldashev\LaravelQueueRabbitMQ\Consumer;

/**
 * Adapt the RabbitMQ consumer's legacy worker hooks to Laravel 13.
 */
final class PlatformRabbitConsumer extends Consumer
{
    /**
     * @param  string|Job|null  $connectionName  Connection name, or the job from the RabbitMQ loop
     * @param  string|WorkerOptions|null  $queue  Queue name, or options from the RabbitMQ loop
     */
    protected function registerTimeoutHandler($connectionName, $queue, $job = null, ?WorkerOptions $options = null)
    {
        if ($connectionName instanceof Job && $queue instanceof WorkerOptions) {
            parent::registerTimeoutHandler($connectionName->getConnectionName(), $connectionName->getQueue(), $connectionName, $queue);

            return;
        }

        if ($connectionName instanceof Job || $queue instanceof WorkerOptions || $options === null) {
            throw new LogicException('Worker options are required to register a job timeout.');
        }

        parent::registerTimeoutHandler($connectionName, $queue, $job, $options);
    }

    protected function stopIfNecessary(WorkerOptions $options, $lastRestart, $startTime = 0, $job = null, ?Job $currentJob = null)
    {
        // The RabbitMQ loop passes its job counter before the current job and expects an exit code.
        if (is_int($job)) {
            $this->jobsProcessed = $job;
            $status = parent::stopIfNecessary($options, $lastRestart, $startTime, $currentJob);

            return $status[0] ?? null;
        }

        return parent::stopIfNecessary($options, $lastRestart, $startTime, $job);
    }
}
