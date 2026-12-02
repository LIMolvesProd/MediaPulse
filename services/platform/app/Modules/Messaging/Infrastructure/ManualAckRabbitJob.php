<?php

declare(strict_types=1);

namespace App\Modules\Messaging\Infrastructure;

use Throwable;
use VladimirYuldashev\LaravelQueueRabbitMQ\Queue\Jobs\RabbitMQJob;

final class ManualAckRabbitJob extends RabbitMQJob
{
    public function markAsFailed(): void
    {
        $this->failed = true;
    }

    public function fail($e = null): void
    {
        if ($this->isDeleted()) {
            return;
        }

        try {
            // Laravel calls the job's failure hook and stores the failure before the broker moves it to the DLQ.
            parent::fail($e);
            $this->getRabbitMQ()->reject($this);
        } catch (Throwable $error) {
            $this->disconnect($error);
        }
    }

    public function release($delay = 0): void
    {
        try {
            parent::release($delay);
        } catch (Throwable $error) {
            $this->disconnect($error);
        }
    }

    public function deadLetter(): void
    {
        $this->markAsFailed();
        $this->delete();

        try {
            $this->getRabbitMQ()->reject($this);
        } catch (Throwable $error) {
            $this->disconnect($error);
        }
    }

    private function disconnect(Throwable $error): never
    {
        try {
            $this->getRabbitMQ()->getConnection()->close();
        } finally {
            throw $error;
        }
    }
}
