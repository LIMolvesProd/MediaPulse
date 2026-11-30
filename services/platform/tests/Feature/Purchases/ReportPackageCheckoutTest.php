<?php

declare(strict_types=1);

namespace Tests\Feature\Purchases;

use App\Models\User;
use App\Modules\Identity\Domain\Workspace;
use App\Modules\Reporting\Application\RequestReport;
use Illuminate\Foundation\Testing\RefreshDatabase;
use Illuminate\Http\Client\Request;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\Http;
use Illuminate\Support\Facades\Queue;
use Illuminate\Support\Str;
use Tests\TestCase;

final class ReportPackageCheckoutTest extends TestCase
{
    use RefreshDatabase;

    private const string PAYMENT_ID = '8cfa6b5a-af4c-40fa-9465-2f3623c38c77';

    protected function setUp(): void
    {
        parent::setUp();
        config(['purchases.payments_url' => 'http://payments.test', 'purchases.internal_token' => 'test-token']);
        Http::preventStrayRequests();
    }

    public function test_checkout_uses_the_catalog_price_and_replays_the_same_order(): void
    {
        Http::fake([
            'http://payments.test/payments' => fn (Request $request) => Http::response($this->payment($request['order_id'], 'pending'), 201),
        ]);
        $workspace = $this->signInToWorkspace();
        $url = "/workspaces/{$workspace->id}/purchase";

        $this->get($url)->assertOk()->assertSee('Купить')->assertSee('500');
        $form = $this->form() + ['price_kopecks' => 1, 'bank_account_id' => 'other'];
        $response = $this->post($url, $form)->assertRedirect();
        $this->post($url, $form)->assertRedirect($response->headers->get('Location'));
        $this->assertDatabaseCount('package_orders', 1);
        Http::assertSentCount(1);
        Http::assertSent(fn (Request $request): bool => $request['amount_kopecks'] === 50000
            && $request['bank_account_id'] === 'acct-demo'
            && $request->hasHeader('Idempotency-Key', 'order-'.$request['order_id'].'-create-payment'));
    }

    public function test_status_page_reads_payment_and_an_activated_package_can_be_used_for_a_report(): void
    {
        Queue::fake();
        $workspace = $this->signInToWorkspace();
        $reports = app(RequestReport::class);
        $reports->run($workspace->id);
        $reports->run($workspace->id);
        $reportsUrl = "/workspaces/{$workspace->id}/reports";
        $purchaseUrl = "/workspaces/{$workspace->id}/purchase";
        $this->get($reportsUrl)->assertSee('Квота и покупка отчётов');
        $this->post($reportsUrl)->assertSessionHasErrors('report');

        Http::fake([
            'http://payments.test/payments' => function (Request $request) {
                $orderId = $request['order_id'];
                foreach (['reserve' => 'held', 'activate' => 'captured'] as $operation => $state) {
                    $this->postJson("/internal/orders/{$orderId}/{$operation}", [
                        'payment_id' => self::PAYMENT_ID,
                        'payment_state' => $state,
                    ], [
                        'Authorization' => 'Bearer test-token',
                        'Idempotency-Key' => $operation,
                    ])->assertOk();
                }

                return Http::response($this->payment($orderId, 'captured'), 201);
            },
            'http://payments.test/payments/'.self::PAYMENT_ID => fn () => Http::response($this->payment(
                (string) DB::table('package_orders')->value('id'),
                'captured',
            )),
        ]);

        $statusUrl = $this->post($purchaseUrl, $this->form())->assertRedirect()->headers->get('Location');
        $this->get($statusUrl)->assertOk()->assertSee('Деньги списаны')->assertSee('Пакет начислен')
            ->assertSee('Перейти к созданию отчёта')->assertDontSee('Продолжить оплату');
        $this->get($purchaseUrl)->assertSeeInOrder(['Доступно купленных отчётов', '<dd>10</dd>'], escape: false);
        $this->post($reportsUrl)->assertRedirect($reportsUrl)->assertSessionHasNoErrors();
        $this->assertDatabaseHas('report_snapshots', ['workspace_id' => $workspace->id, 'quota_source' => 'paid']);
        $this->get($purchaseUrl)->assertSeeInOrder(['Доступно купленных отчётов', '<dd>9</dd>'], escape: false);
    }

    public function test_checkout_can_recover_the_same_payment_after_an_unavailable_response(): void
    {
        $workspace = $this->signInToWorkspace();
        $url = "/workspaces/{$workspace->id}/purchase";
        $attempts = 0;
        Http::fake([
            'http://payments.test/payments' => function (Request $request) use (&$attempts) {
                return ++$attempts === 1 ? Http::response(status: 503) : Http::response($this->payment($request['order_id'], 'pending'));
            },
            'http://payments.test/payments/'.self::PAYMENT_ID.'/execute' => fn () => Http::response($this->payment(
                (string) DB::table('package_orders')->value('id'),
                'pending',
            )),
        ]);
        $statusUrl = $this->post($url, $this->form())->assertRedirect()->assertSessionHasErrors('purchase')
            ->headers->get('Location');
        $orderId = (string) DB::table('package_orders')->value('id');
        $this->get($statusUrl)->assertOk()->assertSee('Статус пока неизвестен');
        $this->post($statusUrl.'/retry')->assertRedirect($statusUrl)->assertSessionHasNoErrors();
        $this->post($statusUrl.'/retry')->assertRedirect($statusUrl)->assertSessionHasNoErrors();
        $this->assertDatabaseHas('package_orders', ['id' => $orderId, 'payment_id' => self::PAYMENT_ID, 'package_status' => null]);
        $this->assertDatabaseCount('package_orders', 1);
        Http::assertSentCount(3);
        $createRequests = Http::recorded(fn (Request $request): bool => $request->url() === 'http://payments.test/payments');
        self::assertCount(2, $createRequests);
        foreach ($createRequests as [$request]) {
            self::assertTrue($request->hasHeader('Idempotency-Key', 'order-'.$orderId.'-create-payment'));
            self::assertSame($orderId, $request['order_id']);
        }
        Http::assertSent(fn (Request $request): bool => $request->url() === 'http://payments.test/payments/'.self::PAYMENT_ID.'/execute');
    }

    public function test_a_captured_payment_without_activation_does_not_add_quota(): void
    {
        $workspace = $this->signInToWorkspace();
        $url = "/workspaces/{$workspace->id}/purchase";
        Http::fake([
            'http://payments.test/payments' => fn (Request $request) => Http::response($this->payment($request['order_id'], 'captured'), 201),
            'http://payments.test/payments/'.self::PAYMENT_ID => fn () => Http::response($this->payment(
                (string) DB::table('package_orders')->value('id'),
                'captured',
            )),
        ]);

        $statusUrl = $this->post($url, $this->form())->assertRedirect()->headers->get('Location');
        $this->get($statusUrl)->assertSee('Деньги списаны')->assertSee('Ожидает начисления')->assertDontSee('Пакет начислен');
        $this->get($url)->assertSeeInOrder(['Доступно купленных отчётов', '<dd>0</dd>'], escape: false);
    }

    public function test_declined_payment_closes_the_order_and_other_workspaces_cannot_read_or_retry_it(): void
    {
        $workspace = $this->signInToWorkspace();
        $url = "/workspaces/{$workspace->id}/purchase";
        Http::fake([
            'http://payments.test/payments' => fn (Request $request) => Http::response($this->payment($request['order_id'], 'declined'), 201),
            'http://payments.test/payments/'.self::PAYMENT_ID => fn () => Http::response($this->payment(
                (string) DB::table('package_orders')->value('id'),
                'declined',
            )),
        ]);
        $statusUrl = $this->post($url, $this->form())->assertRedirect()->headers->get('Location');
        $this->get($statusUrl)->assertOk()->assertSee('Банк отклонил платёж')->assertDontSee('Продолжить оплату');
        $this->assertDatabaseHas('package_orders', ['status' => 'failed', 'payment_id' => self::PAYMENT_ID, 'package_status' => null]);
        $this->get($url)->assertSee('Купить');

        $other = $this->signInToWorkspace();
        $this->get($statusUrl)->assertForbidden();
        $this->post($statusUrl.'/retry')->assertForbidden();
        $otherOrderUrl = "/workspaces/{$other->id}/purchase/".DB::table('package_orders')->value('id');
        $this->get($otherOrderUrl)->assertNotFound();
        $this->post($otherOrderUrl.'/retry')->assertNotFound();
        Http::assertSentCount(2);
    }

    private function signInToWorkspace(): Workspace
    {
        $workspace = Workspace::create(['name' => 'Newsroom']);
        $member = User::factory()->create();
        $workspace->members()->attach($member);
        $this->actingAs($member);

        return $workspace;
    }

    /** @return array{package_code: string, purchase_key: string} */
    private function form(): array
    {
        return ['package_code' => 'reports-10', 'purchase_key' => Str::uuid()->toString()];
    }

    /** @return array{id: string, order_id: string, amount_kopecks: int, currency: string, state: string} */
    private function payment(string $orderId, string $state): array
    {
        return [
            'id' => self::PAYMENT_ID,
            'order_id' => $orderId,
            'amount_kopecks' => 50000,
            'currency' => 'RUB',
            'state' => $state,
        ];
    }
}
