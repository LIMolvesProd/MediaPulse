<?php

declare(strict_types=1);

namespace App\Modules\Purchases\Infrastructure;

use App\Modules\Purchases\Domain\PaymentState;
use Illuminate\Http\Client\PendingRequest;
use Illuminate\Http\Client\Response;
use Illuminate\Support\Facades\Http;
use Illuminate\Support\Str;
use stdClass;
use UnexpectedValueException;

final class PaymentsClient
{
    public function configured(): bool
    {
        return filled(config('purchases.payments_url')) && filled(config('purchases.internal_token'));
    }

    /** @return array{id: string, state: PaymentState} */
    public function create(stdClass $order): array
    {
        $response = $this->request()
            ->withHeaders(['Idempotency-Key' => 'order-'.$order->id.'-create-payment'])
            ->post('/payments', [
                'order_id' => $order->id,
                'amount_kopecks' => (int) $order->price_kopecks,
                'currency' => 'RUB',
                'bank_account_id' => config('purchases.bank_account_id'),
            ]);

        return $this->payment($response, $order);
    }

    /** @return array{id: string, state: PaymentState} */
    public function execute(stdClass $order): array
    {
        return $this->payment($this->request()->post('/payments/'.$order->payment_id.'/execute'), $order);
    }

    public function state(stdClass $order): PaymentState
    {
        return $this->payment($this->request()->get('/payments/'.$order->payment_id), $order)['state'];
    }

    private function request(): PendingRequest
    {
        return Http::baseUrl((string) config('purchases.payments_url'))
            ->acceptJson()
            ->withoutRedirecting()
            ->connectTimeout(2)
            ->timeout(12);
    }

    /** @return array{id: string, state: PaymentState} */
    private function payment(Response $response, stdClass $order): array
    {
        if (! $response->successful()) {
            throw new UnexpectedValueException('Payments returned HTTP '.$response->status().'.');
        }

        $id = $response->json('id');
        $state = $response->json('state');
        if (! is_string($id) || ! Str::isUuid($id)
            || ($order->payment_id !== null && $order->payment_id !== $id)
            || $response->json('order_id') !== $order->id
            || $response->json('amount_kopecks') !== (int) $order->price_kopecks
            || $response->json('currency') !== 'RUB'
            || ! is_string($state) || ($paymentState = PaymentState::tryFrom($state)) === null) {
            throw new UnexpectedValueException('Payments returned an invalid payment for the order.');
        }

        return ['id' => $id, 'state' => $paymentState];
    }
}
