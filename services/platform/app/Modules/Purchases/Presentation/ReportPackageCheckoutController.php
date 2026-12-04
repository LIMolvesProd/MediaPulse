<?php

declare(strict_types=1);

namespace App\Modules\Purchases\Presentation;

use App\Modules\Identity\Domain\Workspace;
use App\Modules\Purchases\Application\PackageOrders;
use App\Modules\Purchases\Application\PurchaseError;
use App\Modules\Purchases\Application\ReportPackageCheckout;
use App\Modules\Purchases\Domain\PaymentState;
use App\Modules\Purchases\Infrastructure\PaymentsClient;
use App\Modules\Reporting\Application\ReportQuota;
use Illuminate\Http\Client\ConnectionException;
use Illuminate\Http\RedirectResponse;
use Illuminate\Support\Str;
use Illuminate\View\View;
use stdClass;
use UnexpectedValueException;

final class ReportPackageCheckoutController
{
    public function __construct(private readonly PackageOrders $orders, private readonly PaymentsClient $payments) {}

    public function index(Workspace $workspace, ReportQuota $quota): View
    {
        return view('purchases.index', [
            'workspace' => $workspace,
            'catalog' => config('purchases.catalog'),
            'available' => $quota->available($workspace->id),
            'activeOrder' => $this->orders->activeForWorkspace($workspace->id),
            'purchaseKey' => Str::uuid()->toString(),
            'configured' => $this->payments->configured(),
        ]);
    }

    public function store(BuyReportPackageRequest $request, Workspace $workspace, ReportPackageCheckout $checkout): RedirectResponse
    {
        abort_unless($this->payments->configured(), 503);

        try {
            $result = $this->orders->create($workspace->id, $request->string('package_code')->toString(), $request->string('purchase_key')->toString());
        } catch (PurchaseError $error) {
            if ($error->errorCode === 'active_order_exists') {
                return to_route('workspaces.purchase.show', [$workspace, $error->orderId]);
            }

            return to_route('workspaces.purchase.index', $workspace)
                ->withErrors(['purchase' => 'Не удалось создать заказ.']);
        }

        $order = $this->orders->findForWorkspace($workspace->id, (string) $result['id']);
        abort_if($order === null, 404);

        if ($order->payment_id !== null) {
            return to_route('workspaces.purchase.show', [$workspace, $order->id]);
        }

        return $this->pay($workspace, $order, $checkout);
    }

    public function show(Workspace $workspace, string $order, ReportPackageCheckout $checkout): View
    {
        $order = $this->orders->findForWorkspace($workspace->id, $order);
        abort_if($order === null, 404);

        $paymentState = PaymentState::tryFrom((string) $order->observed_payment_state);
        if ($this->payments->configured() && $order->payment_id !== null) {
            try {
                $liveState = $this->payments->state($order);
                if ($paymentState === null || $paymentState->canAdvanceTo($liveState)) {
                    $paymentState = $liveState;
                }
            } catch (ConnectionException|UnexpectedValueException $error) {
                report($error);
            }
        }

        return view('purchases.show', [
            'workspace' => $workspace,
            'order' => $order,
            'paymentState' => $paymentState,
            'canContinue' => $this->payments->configured() && $checkout->canContinue($order),
        ]);
    }

    public function retry(Workspace $workspace, string $order, ReportPackageCheckout $checkout): RedirectResponse
    {
        $record = $this->orders->findForWorkspace($workspace->id, $order);
        abort_if($record === null, 404);
        abort_unless($this->payments->configured(), 503);

        return $this->pay($workspace, $record, $checkout);
    }

    private function pay(Workspace $workspace, stdClass $order, ReportPackageCheckout $checkout): RedirectResponse
    {
        $redirect = to_route('workspaces.purchase.show', [$workspace, $order->id]);

        try {
            $checkout->pay($order);
        } catch (ConnectionException|UnexpectedValueException $error) {
            report($error);

            return $redirect->withErrors(['purchase' => 'Результат платежа пока неизвестен. Проверьте статус заказа.']);
        }

        return $redirect;
    }
}
