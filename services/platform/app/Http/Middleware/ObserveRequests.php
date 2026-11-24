<?php

namespace App\Http\Middleware;

use App\Observability\HttpRequestMetrics;
use Closure;
use Illuminate\Http\Request;
use Illuminate\Routing\Route;
use Illuminate\Support\Facades\Context;
use Illuminate\Support\Facades\Log;
use Illuminate\Support\Str;
use Symfony\Component\HttpFoundation\Response;

final class ObserveRequests
{
    private const ID_HEADER = 'X-Correlation-ID';

    private const HTTP_METHODS = ['GET', 'HEAD', 'POST', 'PUT', 'PATCH', 'DELETE', 'OPTIONS'];

    public function __construct(private readonly HttpRequestMetrics $metrics) {}

    /** @param Closure(Request): Response $next */
    public function handle(Request $request, Closure $next): Response
    {
        $id = $request->headers->get(self::ID_HEADER);
        if ($id === null || preg_match('/\A[A-Za-z0-9._-]{1,128}\z/', $id) !== 1) {
            $id = Str::uuid()->toString();
        }

        return Context::scope(function () use ($request, $next, $id): Response {
            $startedAt = hrtime(true);
            $response = $next($request);
            $response->headers->set(self::ID_HEADER, $id);

            if (! in_array($request->path(), ['up', 'metrics'], true)) {
                $this->record($request, $response, (hrtime(true) - $startedAt) / 1_000_000_000);
            }

            return $response;
        }, ['correlation_id' => $id]);
    }

    private function record(Request $request, Response $response, float $seconds): void
    {
        $route = $request->route();
        $routeLabel = $route instanceof Route ? '/'.ltrim($route->uri(), '/') : 'unmatched';
        $method = $request->getMethod();
        $methodLabel = in_array($method, self::HTTP_METHODS, true) ? $method : 'OTHER';
        $status = $response->getStatusCode();

        $this->metrics->record($methodLabel, $routeLabel, $status, $seconds);

        Log::info('http.request', [
            'method' => $methodLabel,
            'route' => $routeLabel,
            'status' => $status,
            'duration_ms' => round($seconds * 1000, 2),
        ]);
    }
}
