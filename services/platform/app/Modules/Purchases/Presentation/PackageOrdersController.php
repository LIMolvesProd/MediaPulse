<?php

declare(strict_types=1);

namespace App\Modules\Purchases\Presentation;

use App\Modules\Identity\Domain\Workspace;
use App\Modules\Purchases\Application\PackageOrders;
use App\Modules\Purchases\Application\PurchaseError;
use Closure;
use Illuminate\Http\JsonResponse;
use Illuminate\Http\Request;
use Illuminate\Support\Facades\Validator;
use Illuminate\Validation\Rule;

final class PackageOrdersController
{
    public function catalog(Workspace $workspace): JsonResponse
    {
        return response()->json(['data' => array_values(config('purchases.catalog'))]);
    }

    public function create(Request $request, Workspace $workspace, PackageOrders $orders): JsonResponse
    {
        return $this->result(function () use ($request, $workspace, $orders): array {
            $input = $this->validate($request, ['package_code' => ['required', 'string', 'max:64']]);

            return $orders->create($workspace->id, $input['package_code'], $input['key']);
        }, 201);
    }

    public function operate(Request $request, string $order, string $operation, PackageOrders $orders): JsonResponse
    {
        return $this->result(function () use ($request, $order, $operation, $orders): array {
            $secret = config('purchases.internal_token');
            if (! is_string($secret) || $secret === '') {
                throw new PurchaseError(503, 'temporarily_unavailable', 'Purchase commands are unavailable.');
            }
            if (! hash_equals($secret, (string) $request->bearerToken())) {
                throw new PurchaseError(401, 'unauthorized', 'A valid service token is required.');
            }

            $input = $this->validate($request, [
                'payment_id' => ['required', 'uuid'],
                'payment_state' => $operation === 'cancel' ? ['missing'] : ['required', Rule::in(['held', 'captured'])],
            ]);

            return $orders->execute(strtolower($order), $operation, $input['key'], strtolower($input['payment_id']), $input['payment_state'] ?? null);
        });
    }

    /**
     * @param  array<string, list<mixed>>  $rules
     * @return array<string, mixed>
     */
    private function validate(Request $request, array $rules): array
    {
        $body = $request->isJson() ? $request->json()->all() : $request->request->all();
        $validator = Validator::make(
            ['key' => $request->header('Idempotency-Key')] + $body,
            $rules + ['key' => ['required', 'string', 'regex:/\A[A-Za-z0-9._-]{1,128}\z/']],
        );

        if ($validator->fails()) {
            throw new PurchaseError(422, 'invalid_request', $validator->errors()->first());
        }

        return $validator->validated();
    }

    private function result(Closure $call, int $status = 200): JsonResponse
    {
        try {
            return response()->json($call(), $status);
        } catch (PurchaseError $error) {
            $body = ['code' => $error->errorCode, 'message' => $error->getMessage()];
            if ($error->orderId !== null) {
                $body['order_id'] = $error->orderId;
            }

            return response()->json($body, $error->status);
        }
    }
}
