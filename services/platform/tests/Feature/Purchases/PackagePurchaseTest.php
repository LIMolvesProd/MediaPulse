<?php

declare(strict_types=1);

namespace Tests\Feature\Purchases;

use App\Models\User;
use App\Modules\Identity\Domain\Workspace;
use Illuminate\Database\UniqueConstraintViolationException;
use Illuminate\Foundation\Testing\RefreshDatabase;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Str;
use Illuminate\Testing\TestResponse;
use Tests\TestCase;

final class PackagePurchaseTest extends TestCase
{
    use RefreshDatabase;

    public function test_a_member_orders_a_catalog_package_and_activation_only_grants_it_once(): void
    {
        $workspace = $this->workspace();
        $orders = "/workspaces/{$workspace->id}/orders";
        $this->getJson("/workspaces/{$workspace->id}/packages")
            ->assertOk()->assertJsonPath('data.0.price_kopecks', 50000);
        $payload = ['package_code' => 'reports-10', 'price_kopecks' => 1];
        $order = $this->postJson($orders, $payload, ['Idempotency-Key' => 'create-1'])
            ->assertCreated()->assertJsonPath('price_kopecks', 50000)->json('id');
        self::assertIsString($order);

        $this->postJson($orders, $payload, ['Idempotency-Key' => 'create-1'])
            ->assertCreated()->assertJsonPath('id', $order);
        $this->postJson($orders, ['package_code' => 'changed'], ['Idempotency-Key' => 'create-1'])
            ->assertConflict()->assertJsonPath('code', 'idempotency_conflict');
        $this->postJson($orders, $payload, ['Idempotency-Key' => 'another'])
            ->assertConflict()->assertJsonPath('order_id', $order);

        config(['purchases.internal_token' => 'test-token']);
        $payment = Str::uuid()->toString();
        $reserve = ['payment_id' => $payment, 'payment_state' => 'held'];
        $activate = ['payment_id' => $payment, 'payment_state' => 'captured'];
        $this->operation($order, 'activate', $activate, 'activate-1')->assertConflict();
        $this->operation($order, 'reserve', $reserve, 'reserve-1')
            ->assertOk()->assertJsonPath('package_status', 'reserved')->assertJsonPath('activated_reports', 0);
        $response = $this->operation($order, 'activate', $activate, 'activate-1')
            ->assertOk()->assertJsonPath('status', 'completed')->assertJsonPath('activated_reports', 10)->json();
        $this->operation($order, 'activate', $activate, 'activate-1')->assertOk()->assertExactJson($response);
        $this->operation($order, 'reserve', $reserve, 'reserve-1')->assertOk()->assertJsonPath('package_status', 'reserved');
        $this->operation($order, 'activate', ['payment_id' => Str::uuid()->toString()] + $activate, 'activate-1')
            ->assertConflict()->assertJsonPath('code', 'idempotency_conflict');
        $this->operation($order, 'activate', ['payment_state' => 'held'] + $activate, 'activate-1')
            ->assertConflict()->assertJsonPath('code', 'idempotency_conflict');
        $this->operation($order, 'cancel', ['payment_id' => $payment], 'cancel-1')
            ->assertConflict()->assertJsonPath('code', 'invalid_transition');
        $this->assertDatabaseCount('package_orders', 1);
        $this->assertDatabaseHas('package_orders', ['id' => $order, 'package_status' => 'active', 'report_count' => 10]);
        $this->postJson($orders, $payload, ['Idempotency-Key' => 'after-completion'])
            ->assertCreated()->assertJsonPath('status', 'created');
    }

    public function test_a_cancelled_reservation_cannot_be_activated_and_can_be_replayed(): void
    {
        $workspace = $this->workspace();
        config(['purchases.internal_token' => 'test-token']);
        $order = $this->postJson("/workspaces/{$workspace->id}/orders", ['package_code' => 'reports-10'], ['Idempotency-Key' => 'create-1'])
            ->assertCreated()->json('id');
        $payment = ['payment_id' => Str::uuid()->toString()];
        $this->operation($order, 'reserve', $payment + ['payment_state' => 'held'], 'reserve-1')->assertOk();
        $cancel = $this->operation($order, 'cancel', $payment, 'cancel-1')->assertOk()
            ->assertJsonPath('package_status', 'cancelled')->assertJsonPath('status', 'processing')
            ->assertJsonPath('activated_reports', 0)->json();
        $this->operation($order, 'cancel', $payment, 'cancel-1')->assertOk()->assertExactJson($cancel);
        $this->operation($order, 'activate', $payment + ['payment_state' => 'captured'], 'activate-1')
            ->assertConflict()->assertJsonPath('code', 'invalid_transition');
        $this->operation($order, 'reserve', $payment + ['payment_state' => 'held'], 'reserve-2')->assertConflict();
        $this->assertDatabaseHas('package_orders', ['id' => $order, 'package_status' => 'cancelled']);
        $this->assertDatabaseCount('package_order_operations', 2);
    }

    public function test_workspace_membership_and_service_authentication_are_required(): void
    {
        $this->workspace();
        $other = Workspace::create(['name' => 'Private']);
        $this->getJson("/workspaces/{$other->id}/packages")->assertForbidden();
        $this->postJson("/workspaces/{$other->id}/orders", ['package_code' => 'reports-10'])->assertForbidden();

        $id = Str::uuid()->toString();
        $this->operation($id, 'cancel', ['payment_id' => $id], 'cancel-1')->assertServiceUnavailable();
        config(['purchases.internal_token' => 'test-token']);
        $this->postJson("/internal/orders/{$id}/cancel", ['payment_id' => $id], ['Idempotency-Key' => 'cancel-1'])
            ->assertUnauthorized();
        $this->operation($id, 'cancel', ['payment_id' => $id], 'cancel-1')->assertNotFound();
        $this->assertDatabaseCount('package_orders', 0);
    }

    public function test_a_payment_cannot_be_linked_to_two_orders(): void
    {
        config(['purchases.internal_token' => 'test-token']);
        $payment = ['payment_id' => Str::uuid()->toString(), 'payment_state' => 'held'];
        $first = $this->workspace();
        $second = $this->workspace();
        $first->members()->attach($this->app['auth']->user());
        $createOrder = fn (Workspace $workspace): string => $this->postJson("/workspaces/{$workspace->id}/orders",
            ['package_code' => 'reports-10'], ['Idempotency-Key' => 'create-1'])->assertCreated()->json('id');
        $this->operation($createOrder($first), 'reserve', $payment, 'reserve-1')->assertOk();
        $secondOrder = $createOrder($second);
        $this->operation($secondOrder, 'reserve', $payment, 'reserve-1')
            ->assertConflict()->assertJsonPath('code', 'payment_mismatch');
        $this->assertDatabaseHas('package_orders', ['id' => $secondOrder, 'status' => 'created', 'payment_id' => null]);
    }

    public function test_the_database_refuses_a_second_active_order_for_one_workspace(): void
    {
        $workspace = $this->workspace();
        $payload = ['package_code' => 'reports-10'];
        $url = "/workspaces/{$workspace->id}/orders";
        $this->postJson($url, $payload + ['key' => 'body-key'])->assertUnprocessable();
        $id = $this->postJson($url, $payload, ['Idempotency-Key' => 'create-1'])->assertCreated()->json('id');
        $existing = (array) DB::table('package_orders')->where('id', $id)->first();

        $this->expectException(UniqueConstraintViolationException::class);

        DB::transaction(static fn () => DB::table('package_orders')->insert([
            'id' => Str::uuid()->toString(),
            'idempotency_key' => 'another-key',
            'status' => 'processing',
        ] + $existing));
    }

    private function workspace(): Workspace
    {
        $user = User::factory()->create();
        $workspace = Workspace::create(['name' => 'Newsroom']);
        $workspace->members()->attach($user);
        $this->actingAs($user);

        return $workspace;
    }

    /** @param array<string, string> $body */
    private function operation(string $id, string $operation, array $body, string $key): TestResponse
    {
        return $this->postJson("/internal/orders/{$id}/{$operation}", $body, [
            'Idempotency-Key' => $key,
            'Authorization' => 'Bearer test-token',
        ]);
    }
}
