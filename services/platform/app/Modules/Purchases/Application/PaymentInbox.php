<?php

declare(strict_types=1);

namespace App\Modules\Purchases\Application;

use App\Modules\Purchases\Domain\PaymentState;
use App\Modules\Purchases\Domain\PaymentStateChanged;
use Illuminate\Database\UniqueConstraintViolationException;
use Illuminate\Support\Facades\DB;

final class PaymentInbox
{
    public function receive(PaymentStateChanged $event): void
    {
        DB::transaction(function () use ($event): void {
            $inserted = DB::table('payment_inbox')->insertOrIgnore([
                'event_id' => $event->eventId,
                'payment_id' => $event->paymentId,
                'order_id' => $event->orderId,
                'outcome' => 'ignored',
            ]);

            if ($inserted === 0) {
                return;
            }

            $outcome = $this->apply($event);
            DB::table('payment_inbox')->where('event_id', $event->eventId)->update(['outcome' => $outcome]);
        });
    }

    private function apply(PaymentStateChanged $event): string
    {
        $orders = DB::table('package_orders')->where('id', $event->orderId);
        $order = $orders->lockForUpdate()->first();
        if ($order === null || (int) $order->price_kopecks !== $event->amountKopecks
            || ($order->payment_id !== null && $order->payment_id !== $event->paymentId)) {
            return 'order_mismatch';
        }

        $current = PaymentState::tryFrom((string) $order->observed_payment_state);
        if (($current !== null && ! $current->canAdvanceTo($event->state))
            || ($order->payment_event_at !== null && strcmp($event->occurredAt, $order->payment_event_at) < 0)) {
            return 'stale';
        }

        try {
            DB::transaction(fn () => $orders->update([
                'payment_id' => $event->paymentId,
                'observed_payment_state' => $event->state->value,
                'payment_event_at' => $event->occurredAt,
            ]));
        } catch (UniqueConstraintViolationException) {
            return 'order_mismatch';
        }

        return 'applied';
    }
}
