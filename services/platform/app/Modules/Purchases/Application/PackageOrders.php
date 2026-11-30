<?php

declare(strict_types=1);

namespace App\Modules\Purchases\Application;

use Illuminate\Database\UniqueConstraintViolationException;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Str;
use stdClass;

final class PackageOrders
{
    public function activeForWorkspace(int $workspaceId): ?stdClass
    {
        return DB::table('package_orders')->where('workspace_id', $workspaceId)
            ->whereIn('status', ['created', 'processing'])->first();
    }

    public function findForWorkspace(int $workspaceId, string $orderId): ?stdClass
    {
        return DB::table('package_orders')->where('workspace_id', $workspaceId)
            ->where('id', strtolower($orderId))->first();
    }

    /** @return array<string, scalar|null> */
    public function create(int $workspaceId, string $packageCode, string $key): array
    {
        return DB::transaction(function () use ($workspaceId, $packageCode, $key): array {
            if (DB::table('workspaces')->where('id', $workspaceId)->lockForUpdate()->first() === null) {
                throw new PurchaseError(404, 'workspace_not_found', 'Workspace not found.');
            }

            $orders = DB::table('package_orders')->where('workspace_id', $workspaceId);
            $previous = (clone $orders)->where('idempotency_key', $key)->first();
            if ($previous !== null) {
                if ($previous->package_code !== $packageCode) {
                    throw new PurchaseError(409, 'idempotency_conflict', 'The key already belongs to another request.');
                }

                return $this->response($previous);
            }

            $activeOrder = $this->activeForWorkspace($workspaceId)?->id;
            if ($activeOrder !== null) {
                throw new PurchaseError(409, 'active_order_exists', 'The workspace already has an active order.', (string) $activeOrder);
            }

            $catalog = config('purchases.catalog');
            $package = $catalog[$packageCode] ?? null;
            if ($package === null) {
                throw new PurchaseError(422, 'unknown_package', 'Package not found in the catalog.');
            }

            $row = $package + [
                'id' => Str::uuid()->toString(),
                'workspace_id' => $workspaceId,
                'idempotency_key' => $key,
                'status' => 'created',
                'package_status' => null,
                'payment_id' => null,
            ];
            DB::table('package_orders')->insert($row);

            return $this->response((object) $row);
        });
    }

    /** @return array<string, scalar|null> */
    public function execute(string $orderId, string $operation, string $key, string $paymentId, ?string $paymentState): array
    {
        try {
            return DB::transaction(function () use ($orderId, $operation, $key, $paymentId, $paymentState): array {
                $orders = DB::table('package_orders')->where('id', $orderId);
                $order = $orders->lockForUpdate()->first();
                if ($order === null) {
                    throw new PurchaseError(404, 'order_not_found', 'Order not found.');
                }

                $request = ['order_id' => $orderId, 'operation' => $operation, 'idempotency_key' => $key];
                $fingerprint = hash('sha256', json_encode([$paymentId, $paymentState], JSON_THROW_ON_ERROR));
                $previous = DB::table('package_order_operations')->where($request)->first();
                if ($previous !== null) {
                    if ($previous->fingerprint !== $fingerprint) {
                        throw new PurchaseError(409, 'idempotency_conflict', 'The key already belongs to another request.');
                    }

                    return json_decode((string) $previous->response, true, flags: JSON_THROW_ON_ERROR);
                }

                if ($order->payment_id !== null && $order->payment_id !== $paymentId) {
                    throw new PurchaseError(409, 'payment_mismatch', 'This order belongs to a different payment.');
                }

                if (($operation === 'reserve' && $paymentState !== 'held')
                    || ($operation === 'activate' && $paymentState !== 'captured')) {
                    throw new PurchaseError(422, 'invalid_payment_state', 'The command requires a confirmed payment state.');
                }

                $changes = $this->transition($order, $operation) + ['payment_id' => $paymentId];
                $orders->update($changes);
                $response = $this->response((object) array_replace((array) $order, $changes));
                DB::table('package_order_operations')->insert($request + [
                    'fingerprint' => $fingerprint,
                    'response' => json_encode($response, JSON_THROW_ON_ERROR),
                ]);

                return $response;
            });
        } catch (UniqueConstraintViolationException) {
            throw new PurchaseError(409, 'payment_mismatch', 'This payment is already linked to an order.');
        }
    }

    /** @return array{status: string, package_status: string} */
    private function transition(stdClass $order, string $operation): array
    {
        $package = $order->package_status;
        $allowed = match ($operation) {
            'reserve' => in_array($package, [null, 'reserved'], true),
            'activate' => in_array($package, ['reserved', 'active'], true),
            'cancel' => $package !== 'active',
            default => false,
        };

        if (! $allowed || $order->status === 'failed') {
            throw new PurchaseError(409, 'invalid_transition', 'The command is not allowed in the current package state.');
        }

        return match ($operation) {
            'reserve' => ['status' => 'processing', 'package_status' => 'reserved'],
            'activate' => ['status' => 'completed', 'package_status' => 'active'],
            'cancel' => ['status' => 'processing', 'package_status' => 'cancelled'],
        };
    }

    /** @return array<string, scalar|null> */
    private function response(stdClass $order): array
    {
        return [
            'id' => (string) $order->id,
            'workspace_id' => (int) $order->workspace_id,
            'package_code' => (string) $order->package_code,
            'price_kopecks' => (int) $order->price_kopecks,
            'report_count' => (int) $order->report_count,
            'status' => (string) $order->status,
            'package_status' => $order->package_status,
            'payment_id' => $order->payment_id,
            'activated_reports' => $order->package_status === 'active' ? (int) $order->report_count : 0,
        ];
    }
}
