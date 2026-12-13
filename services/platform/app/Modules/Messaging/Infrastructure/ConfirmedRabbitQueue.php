<?php

declare(strict_types=1);

namespace App\Modules\Messaging\Infrastructure;

use App\Modules\Messaging\Application\PlatformJobQueues;
use PhpAmqpLib\Channel\AMQPChannel;
use PhpAmqpLib\Exchange\AMQPExchangeType;
use RuntimeException;
use VladimirYuldashev\LaravelQueueRabbitMQ\Queue\RabbitMQQueue;

final class ConfirmedRabbitQueue extends RabbitMQQueue
{
    public function preparePlatformQueue(string $name): void
    {
        $this->declareDestination($name);
    }

    protected function createChannel(): AMQPChannel
    {
        $channel = parent::createChannel();
        $channel->confirm_select();

        return $channel;
    }

    protected function declareDestination(string $destination, ?string $exchange = null, string $exchangeType = AMQPExchangeType::DIRECT): void
    {
        if (in_array($destination, PlatformJobQueues::reliable(), true)) {
            $deadLetter = $destination.'.failed';
            $this->declareQueue($deadLetter);
            if (! $this->isQueueExists($destination)) {
                $this->declareQueue($destination, arguments: [
                    ...$this->reliableDeadLetterArguments(),
                    'x-dead-letter-exchange' => '',
                    'x-dead-letter-routing-key' => $deadLetter,
                ]);
            }

            return;
        }

        parent::declareDestination($destination, $exchange, $exchangeType);
    }

    protected function getDelayQueueArguments(string $destination, int $ttl): array
    {
        $arguments = parent::getDelayQueueArguments($destination, $ttl);
        if (in_array($destination, PlatformJobQueues::reliable(), true)) {
            unset($arguments['x-expires']);
            $arguments += $this->reliableDeadLetterArguments();
        }

        return $arguments;
    }

    /** @return array<string, string> */
    private function reliableDeadLetterArguments(): array
    {
        return [
            'x-queue-type' => 'quorum',
            'x-overflow' => 'reject-publish',
            'x-dead-letter-strategy' => 'at-least-once',
        ];
    }

    protected function publishBasic($msg, $exchange = '', $destination = '', $mandatory = false, $immediate = false, $ticket = null): void
    {
        $channel = $this->getChannel();
        $rejected = false;
        $reject = static function () use (&$rejected): void {
            $rejected = true;
        };
        $channel->set_nack_handler($reject);
        $channel->set_return_listener($reject);

        parent::publishBasic($msg, $exchange, $destination, true, $immediate, $ticket);
        $channel->wait_for_pending_acks_returns(5);
        if ($rejected) {
            throw new RuntimeException('RabbitMQ rejected or returned the published job.');
        }
    }
}
