<?php

declare(strict_types=1);

namespace App\Modules\Purchases\Domain;

use DateTimeImmutable;
use DateTimeZone;
use Illuminate\Support\Facades\Validator;
use Illuminate\Validation\Rule;
use InvalidArgumentException;
use JsonException;

final readonly class PaymentStateChanged
{
    private function __construct(
        public string $eventId,
        public string $paymentId,
        public string $orderId,
        public PaymentState $state,
        public int $amountKopecks,
        public string $occurredAt,
    ) {}

    public static function fromJson(string $json): self
    {
        try {
            $event = json_decode($json, true, flags: JSON_THROW_ON_ERROR);
        } catch (JsonException $error) {
            throw new InvalidArgumentException('Malformed payment event JSON.', previous: $error);
        }

        $validator = Validator::make(['event' => $event], [
            'event' => ['required', 'array:event_id,event_type,version,occurred_at,aggregate_id,correlation_id,payload'],
            'event.event_id' => ['required', 'uuid'],
            'event.event_type' => ['required', Rule::in(['payment.state_changed'])],
            'event.version' => ['required', 'integer:strict', 'in:1'],
            'event.occurred_at' => ['required', 'string', 'date', 'regex:/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d{1,9})?(Z|[+-]\d{2}:\d{2})$/D'],
            'event.aggregate_id' => ['required', 'uuid'],
            'event.correlation_id' => ['required', 'string'],
            'event.payload' => ['required', 'array:payment_id,order_id,state,amount_kopecks,currency,last_confirmed_step'],
            'event.payload.payment_id' => ['required', 'uuid'],
            'event.payload.order_id' => ['required', 'uuid'],
            'event.payload.state' => ['required', Rule::enum(PaymentState::class)],
            'event.payload.amount_kopecks' => ['required', 'integer:strict', 'min:1'],
            'event.payload.currency' => ['required', Rule::in(['RUB'])],
            'event.payload.last_confirmed_step' => ['nullable', Rule::in(['authorize', 'reserve', 'capture', 'activate', 'void', 'cancel', 'refund'])],
        ]);

        if ($validator->fails()) {
            throw new InvalidArgumentException('Payment event does not match the v1 contract.');
        }

        $event = $validator->validated()['event'];
        $payload = $event['payload'];
        $paymentId = strtolower($payload['payment_id']);
        if ($paymentId !== strtolower($event['aggregate_id'])) {
            throw new InvalidArgumentException('Payment event aggregate differs from the payload.');
        }

        return new self(
            strtolower($event['event_id']),
            $paymentId,
            strtolower($payload['order_id']),
            PaymentState::from($payload['state']),
            $payload['amount_kopecks'],
            self::utcTimestamp($event['occurred_at']),
        );
    }

    private static function utcTimestamp(string $timestamp): string
    {
        preg_match('/\.(\d{1,9})/', $timestamp, $fraction);
        $seconds = (new DateTimeImmutable($timestamp))->setTimezone(new DateTimeZone('UTC'))->format('Y-m-d\TH:i:s');

        return $seconds.'.'.str_pad($fraction[1] ?? '', 9, '0').'Z';
    }
}
