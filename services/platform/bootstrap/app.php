<?php

use App\Http\Middleware\ObserveRequests;
use App\Modules\Ingestion\Presentation\SimulatorWebhookController;
use App\Modules\Purchases\Presentation\PackageOrdersController;
use App\Observability\HttpRequestMetrics;
use Illuminate\Foundation\Application;
use Illuminate\Foundation\Configuration\Exceptions;
use Illuminate\Foundation\Configuration\Middleware;
use Illuminate\Support\Facades\Route;
use Prometheus\RenderTextFormat;

return Application::configure(basePath: dirname(__DIR__))
    ->withRouting(
        web: __DIR__.'/../routes/web.php',
        commands: __DIR__.'/../routes/console.php',
        health: '/up',
        then: static function (): void {
            Route::post('/internal/sources/webhook', SimulatorWebhookController::class);
            Route::post('/internal/orders/{order}/{operation}', [PackageOrdersController::class, 'operate'])
                ->whereUuid('order')->whereIn('operation', ['reserve', 'activate', 'cancel']);
            Route::get('/metrics', static fn (HttpRequestMetrics $metrics) => response(
                $metrics->render(),
                headers: ['Content-Type' => RenderTextFormat::MIME_TYPE],
            ));
        },
    )
    ->withMiddleware(function (Middleware $middleware): void {
        $middleware->prepend(ObserveRequests::class);
    })
    ->withExceptions(function (Exceptions $exceptions): void {
        //
    })->create();
