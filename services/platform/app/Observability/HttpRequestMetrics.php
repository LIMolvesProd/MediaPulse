<?php

namespace App\Observability;

use Prometheus\CollectorRegistry;
use Prometheus\RenderTextFormat;

final class HttpRequestMetrics
{
    public function __construct(private readonly CollectorRegistry $registry) {}

    public function record(string $method, string $route, int $status, float $seconds): void
    {
        $this->registry->getOrRegisterCounter(
            'platform',
            'http_requests_total',
            'Completed Platform HTTP requests.',
            ['method', 'route', 'status'],
        )->inc([$method, $route, (string) $status]);

        $this->registry->getOrRegisterHistogram(
            'platform',
            'http_request_duration_seconds',
            'Platform HTTP request duration in seconds.',
            ['method', 'route'],
        )->observe($seconds, [$method, $route]);
    }

    public function render(): string
    {
        return (new RenderTextFormat)->render($this->registry->getMetricFamilySamples());
    }
}
