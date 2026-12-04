<?php

declare(strict_types=1);

namespace App\Console\Commands;

use App\Modules\Purchases\Application\PaymentInbox;
use App\Modules\Purchases\Domain\PaymentStateChanged;
use Illuminate\Console\Command;
use Illuminate\Support\Facades\Log;
use InvalidArgumentException;
use RdKafka\Conf;
use RdKafka\KafkaConsumer;
use RdKafka\Message;
use RuntimeException;

final class ConsumePaymentEvents extends Command
{
    protected $signature = 'payments:consume-events';

    protected $description = 'Consume purchase payment events and record them in the Platform inbox';

    public function handle(PaymentInbox $inbox): int
    {
        if (! extension_loaded('rdkafka') || blank(config('purchases.kafka.brokers'))) {
            $this->error('Configure KAFKA_BROKERS and enable the rdkafka extension.');

            return self::FAILURE;
        }

        $consumer = $this->subscribe();
        $stopping = false;
        if (extension_loaded('pcntl')) {
            $this->trap([SIGTERM, SIGINT], static function () use (&$stopping): void {
                $stopping = true;
            });
        }

        while (! $stopping) {
            $message = $consumer->consume(1000);
            if ($message->err === RD_KAFKA_RESP_ERR__TIMED_OUT) {
                continue;
            }
            if ($message->err !== RD_KAFKA_RESP_ERR_NO_ERROR) {
                throw new RuntimeException('Kafka consume failed: '.$message->errstr());
            }

            $this->receive($inbox, $message);
            $consumer->commit($message);
        }

        return self::SUCCESS;
    }

    private function subscribe(): KafkaConsumer
    {
        $conf = new Conf;
        $conf->set('bootstrap.servers', (string) config('purchases.kafka.brokers'));
        $conf->set('group.id', (string) config('purchases.kafka.group'));
        $conf->set('auto.offset.reset', 'earliest');
        $conf->set('enable.auto.commit', 'false');
        $conf->set('enable.auto.offset.store', 'false');
        $consumer = new KafkaConsumer($conf);
        $consumer->subscribe([(string) config('purchases.kafka.topic')]);

        return $consumer;
    }

    private function receive(PaymentInbox $inbox, Message $message): void
    {
        try {
            $event = PaymentStateChanged::fromJson($message->payload ?? '');
        } catch (InvalidArgumentException $error) {
            Log::warning('Discarded invalid payment event', [
                'partition' => $message->partition,
                'offset' => $message->offset,
                'reason' => $error->getMessage(),
            ]);

            return;
        }

        $inbox->receive($event);
    }
}
