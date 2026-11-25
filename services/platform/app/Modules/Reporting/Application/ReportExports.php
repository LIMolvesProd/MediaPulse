<?php

declare(strict_types=1);

namespace App\Modules\Reporting\Application;

use Illuminate\Support\Facades\Storage;
use RuntimeException;

final class ReportExports
{
    /** @param array{total_mentions: int, by_source: array<string, int>} $summary */
    public function store(string $reportId, string $key, array $summary): void
    {
        $disk = Storage::disk('reports');
        foreach (['html', 'csv'] as $format) {
            if (! $disk->put($this->path($reportId, $key, $format), $this->render($format, $summary))) {
                throw new RuntimeException('Could not write report exports.');
            }
        }
    }

    public function discard(string $reportId, string $key): void
    {
        Storage::disk('reports')->deleteDirectory("{$reportId}/{$key}");
    }

    public function path(string $reportId, string $key, string $format): string
    {
        return "{$reportId}/{$key}/report.{$format}";
    }

    /** @param array{total_mentions: int, by_source: array<string, int>} $summary */
    public function render(string $format, array $summary): string
    {
        if ($format === 'html') {
            return view('reports.export', ['summary' => $summary])->render();
        }

        $stream = fopen('php://temp', 'w+b');
        if ($stream === false) {
            throw new RuntimeException('Could not prepare the CSV report.');
        }

        try {
            fputcsv($stream, ['source', 'mentions'], escape: '');
            foreach ($summary['by_source'] as $source => $count) {
                $source = (string) $source;
                if (preg_match('/^(?:[\t\r\n]|\s*[=+\-@])/', $source) === 1) {
                    $source = "'".$source;
                }
                fputcsv($stream, [$source, $count], escape: '');
            }
            fputcsv($stream, ['total', $summary['total_mentions']], escape: '');
            rewind($stream);
            $contents = stream_get_contents($stream);
            if ($contents === false) {
                throw new RuntimeException('Could not read the CSV report.');
            }

            return $contents;
        } finally {
            fclose($stream);
        }
    }
}
