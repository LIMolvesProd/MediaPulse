<?php

namespace App\Providers;

use App\Modules\Ingestion\Application\MentionStore;
use App\Modules\Ingestion\Infrastructure\DatabaseMentionStore;
use App\Modules\Messaging\Infrastructure\PlatformRabbitConsumer;
use Illuminate\Contracts\Debug\ExceptionHandler;
use Illuminate\Support\ServiceProvider;
use Prometheus\CollectorRegistry;
use Prometheus\Storage\APC;
use Prometheus\Storage\InMemory;

class AppServiceProvider extends ServiceProvider
{
    /**
     * Register any application services.
     */
    public function register(): void
    {
        $this->app->bind(MentionStore::class, DatabaseMentionStore::class);
        $this->app->extend('rabbitmq.consumer', fn (): PlatformRabbitConsumer => new PlatformRabbitConsumer(
            $this->app['queue'],
            $this->app['events'],
            $this->app[ExceptionHandler::class],
            $this->app->isDownForMaintenance(...),
        ));

        $this->app->singleton(CollectorRegistry::class, function (): CollectorRegistry {
            $storage = ! $this->app->runningUnitTests() && function_exists('apcu_enabled') && apcu_enabled()
                ? new APC('platform_metrics')
                : new InMemory;

            return new CollectorRegistry($storage, registerDefaultMetrics: false);
        });
    }

    /**
     * Bootstrap any application services.
     */
    public function boot(): void
    {
        //
    }
}
