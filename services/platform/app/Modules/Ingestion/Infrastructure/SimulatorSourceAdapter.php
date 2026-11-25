<?php

declare(strict_types=1);

namespace App\Modules\Ingestion\Infrastructure;

use App\Modules\Ingestion\Application\SourceAdapter;
use App\Modules\Ingestion\Application\SourceBatch;
use Illuminate\Support\Facades\Http;
use InvalidArgumentException;
use RuntimeException;

final readonly class SimulatorSourceAdapter implements SourceAdapter
{
    public function __construct(private string $baseUrl, private string $sourceKey)
    {
        if (! in_array($sourceKey, ['paged', 'cursor'], true)) {
            throw new InvalidArgumentException('Source must be paged or cursor.');
        }
    }

    public function fetch(?string $continuation): SourceBatch
    {
        $query = $this->sourceKey === 'paged'
            ? ['page' => $continuation ?? '1']
            : array_filter(['cursor' => $continuation], static fn (?string $value): bool => $value !== null);
        $response = Http::acceptJson()->timeout(5)->get(
            rtrim($this->baseUrl, '/')."/sources/{$this->sourceKey}/mentions",
            $query + ['limit' => 20],
        );

        if (! $response->ok()) {
            throw new RuntimeException("Source {$this->sourceKey} returned HTTP {$response->status()}.");
        }

        $payload = $response->json();
        $nextKey = $this->sourceKey === 'paged' ? 'next_page' : 'next_cursor';
        if (! is_array($payload) || ! isset($payload['items']) || ! is_array($payload['items'])
            || ! array_is_list($payload['items']) || ! array_key_exists($nextKey, $payload)) {
            throw new RuntimeException("Source {$this->sourceKey} returned an invalid response.");
        }

        $next = $payload[$nextKey];
        if ($next !== null && ! $this->validContinuation($next)) {
            throw new RuntimeException("Source {$this->sourceKey} returned an invalid continuation.");
        }

        return new SourceBatch($payload['items'], $next === null ? null : (string) $next);
    }

    private function validContinuation(mixed $next): bool
    {
        return $this->sourceKey === 'paged'
            ? is_int($next) && $next > 0
            : is_string($next) && $next !== '';
    }
}
