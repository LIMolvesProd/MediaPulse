<?php

declare(strict_types=1);

namespace App\Console\Commands;

use App\Modules\Messaging\Application\JobOutbox;
use App\Modules\Messaging\Application\PlatformJobQueues;
use App\Modules\Messaging\Application\RunPlatformJob;
use App\Modules\Messaging\Infrastructure\ConfirmedRabbitQueue;
use App\Modules\Reporting\Application\ReportQuota;
use App\Modules\Reporting\Domain\ReportQuotaExhausted;
use Illuminate\Console\Command;
use Illuminate\Support\Facades\Queue;
use RuntimeException;
use Throwable;

final class ReplayDeadLetterJob extends Command
{
    protected $signature = 'jobs:replay-dead-letter';

    protected $description = 'Return one failed Platform job to the transactional outbox';

    public function handle(JobOutbox $outbox, ReportQuota $quota): int
    {
        $queue = Queue::connection('rabbitmq');
        if (! $queue instanceof ConfirmedRabbitQueue) {
            throw new RuntimeException('The Platform RabbitMQ driver is required.');
        }

        foreach (PlatformJobQueues::reliable() as $name) {
            $deadLetter = $name.'.failed';
            $queue->declareQueue($deadLetter);
            $message = $queue->getChannel()->basic_get($deadLetter, false);
            if ($message !== null) {
                break;
            }
        }

        if ($message === null) {
            $this->info('No failed Platform jobs.');

            return self::SUCCESS;
        }

        try {
            $payload = json_decode($message->getBody(), true, flags: JSON_THROW_ON_ERROR);
            $serialized = $payload['data']['command'] ?? null;
            $job = is_string($serialized) ? unserialize($serialized, ['allowed_classes' => [RunPlatformJob::class]]) : null;
            if (! $job instanceof RunPlatformJob) {
                throw new RuntimeException('The dead letter is not a Platform outbox job.');
            }

            $outbox->replay($job->outboxId, $quota);
        } catch (Throwable $error) {
            $message->reject(true);
            if ($error instanceof ReportQuotaExhausted) {
                $this->error('The workspace must have available quota before retrying this report.');

                return self::FAILURE;
            }

            throw $error;
        }

        $message->ack();
        $this->info('Dead letter processed.');

        return self::SUCCESS;
    }
}
