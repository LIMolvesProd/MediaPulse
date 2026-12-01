<?php

declare(strict_types=1);

namespace Tests\Feature\Purchases;

use App\Models\User;
use App\Modules\Identity\Domain\Workspace;
use App\Modules\Purchases\Application\PackageOrders;
use App\Modules\Purchases\Application\PaymentInbox;
use App\Modules\Purchases\Domain\PaymentStateChanged;
use Illuminate\Foundation\Testing\RefreshDatabase;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\Http;
use Illuminate\Support\Str;
use InvalidArgumentException;
use Tests\TestCase;

final class PaymentInboxTest extends TestCase
{
    use RefreshDatabase;

    public function test_replay_and_late_hold_do_not_change_a_captured_payment(): void
    {
        $workspace = Workspace::create(['name' => 'Newsroom']);
        $order = app(PackageOrders::class)->create($workspace->id, 'reports-10', 'order-key');
        $paymentId = Str::uuid()->toString();
        $inbox = app(PaymentInbox::class);
        $captured = $this->event((string) $order['id'], $paymentId, 'captured', '2026-12-01T10:01:00Z');
        $held = $this->event((string) $order['id'], $paymentId, 'held', '2026-12-01T10:00:00Z');

        $inbox->receive(PaymentStateChanged::fromJson($captured));
        $inbox->receive(PaymentStateChanged::fromJson($captured));
        $inbox->receive(PaymentStateChanged::fromJson($held));

        $this->assertDatabaseCount('payment_inbox', 2);
        $this->assertDatabaseHas('payment_inbox', ['event_id' => PaymentStateChanged::fromJson($held)->eventId, 'outcome' => 'stale']);
        $this->assertDatabaseHas('package_orders', [
            'id' => $order['id'],
            'payment_id' => $paymentId,
            'observed_payment_state' => 'captured',
            'package_status' => null,
        ]);
    }

    public function test_a_newer_refund_survives_a_late_capture_and_a_newer_invalid_transition(): void
    {
        $workspace = Workspace::create(['name' => 'Newsroom']);
        $order = app(PackageOrders::class)->create($workspace->id, 'reports-10', 'order-key');
        $paymentId = Str::uuid()->toString();
        $inbox = app(PaymentInbox::class);
        $events = [
            ['held', '2026-12-01T10:00:00.123456780Z'],
            ['captured', '2026-12-01T10:00:00.123456779Z'],
            ['refunded', '2026-12-01T18:00:00.123456789+08:00'],
            ['captured', '2026-12-01T10:00:00.123456785Z'],
            ['declined', '2026-12-01T10:02:00Z'],
        ];

        foreach ($events as [$state, $timestamp]) {
            $inbox->receive(PaymentStateChanged::fromJson($this->event((string) $order['id'], $paymentId, $state, $timestamp)));
        }

        $this->assertDatabaseHas('package_orders', [
            'id' => $order['id'],
            'observed_payment_state' => 'refunded',
            'payment_event_at' => '2026-12-01T10:00:00.123456789Z',
        ]);
        self::assertSame(3, DB::table('payment_inbox')->where('outcome', 'stale')->count());
    }

    public function test_events_cannot_move_a_payment_to_another_order_or_change_its_amount(): void
    {
        $orders = app(PackageOrders::class);
        $inbox = app(PaymentInbox::class);
        $workspace = Workspace::create(['name' => 'Newsroom']);
        $other = Workspace::create(['name' => 'Other']);
        $order = $orders->create($workspace->id, 'reports-10', 'order-key');
        $otherOrder = $orders->create($other->id, 'reports-10', 'order-key');
        $paymentId = Str::uuid()->toString();

        $inbox->receive(PaymentStateChanged::fromJson($this->event((string) $order['id'], $paymentId, 'held', '2026-12-01T10:00:00Z', 1)));
        $this->assertDatabaseHas('package_orders', ['id' => $order['id'], 'payment_id' => null]);
        $inbox->receive(PaymentStateChanged::fromJson($this->event((string) $order['id'], $paymentId, 'held', '2026-12-01T10:00:00Z')));
        $inbox->receive(PaymentStateChanged::fromJson($this->event((string) $otherOrder['id'], $paymentId, 'captured', '2026-12-01T10:01:00Z')));

        $this->assertDatabaseHas('package_orders', ['id' => $otherOrder['id'], 'payment_id' => null]);
        self::assertSame(2, DB::table('payment_inbox')->where('outcome', 'order_mismatch')->count());
    }

    public function test_the_checkout_uses_the_stored_state_during_a_payments_outage(): void
    {
        config(['purchases.payments_url' => 'http://payments.test', 'purchases.internal_token' => 'test-token']);
        Http::preventStrayRequests();
        Http::fake(['http://payments.test/payments/*' => Http::response(status: 503)]);
        $workspace = Workspace::create(['name' => 'Newsroom']);
        $user = User::factory()->create();
        $workspace->members()->attach($user);
        $order = app(PackageOrders::class)->create($workspace->id, 'reports-10', 'order-key');
        $event = $this->event((string) $order['id'], Str::uuid()->toString(), 'captured', '2026-12-01T10:01:00Z');
        app(PaymentInbox::class)->receive(PaymentStateChanged::fromJson($event));

        $this->actingAs($user)->get("/workspaces/{$workspace->id}/purchase/{$order['id']}")
            ->assertOk()->assertSee('Деньги списаны')->assertSee('Ожидает начисления');
    }

    public function test_a_payment_amount_must_be_a_json_integer(): void
    {
        $event = $this->event(Str::uuid()->toString(), Str::uuid()->toString(), 'pending', '2026-12-01T10:00:00Z', '50000');

        $this->expectException(InvalidArgumentException::class);
        PaymentStateChanged::fromJson($event);
    }

    private function event(string $orderId, string $paymentId, string $state, string $occurredAt, int|string $amount = 50000): string
    {
        return json_encode([
            'event_id' => Str::uuid()->toString(),
            'event_type' => 'payment.state_changed',
            'version' => 1,
            'occurred_at' => $occurredAt,
            'aggregate_id' => $paymentId,
            'correlation_id' => 'payments-key',
            'payload' => [
                'payment_id' => $paymentId,
                'order_id' => $orderId,
                'state' => $state,
                'amount_kopecks' => $amount,
                'currency' => 'RUB',
            ],
        ], JSON_THROW_ON_ERROR);
    }
}
