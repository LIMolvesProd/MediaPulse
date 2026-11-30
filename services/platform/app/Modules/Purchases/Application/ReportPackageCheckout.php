<?php

declare(strict_types=1);

namespace App\Modules\Purchases\Application;

use App\Modules\Purchases\Domain\PaymentState;
use App\Modules\Purchases\Infrastructure\PaymentsClient;
use Illuminate\Support\Facades\DB;
use stdClass;

final class ReportPackageCheckout
{
    public function __construct(private readonly PaymentsClient $payments) {}

    public function canContinue(stdClass $order): bool
    {
        return in_array($order->status, ['created', 'processing'], true) && $order->package_status !== 'cancelled';
    }

    public function pay(stdClass $order): void
    {
        if (! $this->canContinue($order)) {
            return;
        }

        $payment = $order->payment_id === null ? $this->payments->create($order) : $this->payments->execute($order);

        DB::transaction(function () use ($order, $payment): void {
            $query = DB::table('package_orders')->where('id', $order->id)->where('workspace_id', $order->workspace_id);
            (clone $query)->whereNull('payment_id')->update(['payment_id' => $payment['id']]);

            // An authorization decline is final only before a package has been reserved.
            if ($payment['state'] === PaymentState::Declined) {
                $query->where('payment_id', $payment['id'])->where('status', 'created')->whereNull('package_status')
                    ->update(['status' => 'failed']);
            }
        });
    }
}
