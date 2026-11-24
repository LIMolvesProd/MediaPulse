<?php

namespace Tests\Feature\Observability;

use Illuminate\Support\Facades\Context;
use Illuminate\Support\Facades\Log;
use Illuminate\Support\Facades\Route;
use Illuminate\Support\Str;
use Tests\TestCase;

class RequestTelemetryTest extends TestCase
{
    public function test_it_preserves_a_request_id_through_an_error_response(): void
    {
        Route::get('/telemetry-test-error', static function (): never {
            abort(500);
        });

        $this->withHeader('X-Correlation-ID', 'demo-123')
            ->get('/telemetry-test-error')
            ->assertInternalServerError()
            ->assertHeader('X-Correlation-ID', 'demo-123');
    }

    public function test_it_generates_an_id_when_the_header_is_missing_or_invalid(): void
    {
        $first = $this->get('/login')->assertOk()->headers->get('X-Correlation-ID');
        $second = $this->withHeader('X-Correlation-ID', str_repeat('x', 129))
            ->get('/login')->assertOk()->headers->get('X-Correlation-ID');

        $this->assertTrue(Str::isUuid($first ?? ''));
        $this->assertTrue(Str::isUuid($second ?? ''));
        $this->assertNotSame($first, $second);
    }

    public function test_it_logs_and_measures_application_requests_by_route(): void
    {
        Log::spy();
        Context::add('test_context', 'outer');

        $this->withHeader('X-Correlation-ID', 'demo-123')
            ->get('/login?sample=hidden')
            ->assertOk();

        Log::shouldHaveReceived('info')->once()->with('http.request', \Mockery::on(
            fn (array $fields): bool => $fields['method'] === 'GET'
                && $fields['route'] === '/login'
                && $fields['status'] === 200
                && $fields['duration_ms'] >= 0
        ));
        $this->assertSame('outer', Context::get('test_context'));
        $this->assertFalse(Context::has('correlation_id'));

        $this->get('/unmapped/a')->assertNotFound();
        $this->get('/unmapped/b')->assertNotFound();
        $this->get('/up')->assertOk();
        $this->get('/metrics')->assertOk();

        $this->get('/metrics')->assertOk()
            ->assertSee('platform_http_requests_total{method="GET",route="/login",status="200"} 1', escape: false)
            ->assertSee('platform_http_requests_total{method="GET",route="unmatched",status="404"} 2', escape: false)
            ->assertSee('platform_http_request_duration_seconds_count{method="GET",route="/login"} 1', escape: false)
            ->assertDontSee('route="/metrics"', escape: false)
            ->assertDontSee('route="/up"', escape: false)
            ->assertDontSee('sample=hidden', escape: false);
    }
}
