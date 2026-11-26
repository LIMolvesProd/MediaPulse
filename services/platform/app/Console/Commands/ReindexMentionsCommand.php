<?php

declare(strict_types=1);

namespace App\Console\Commands;

use App\Modules\Search\Application\RebuildMentionIndex;
use Illuminate\Console\Command;
use Illuminate\Http\Client\HttpClientException;
use RuntimeException;

final class ReindexMentionsCommand extends Command
{
    protected $signature = 'mentions:reindex';

    protected $description = 'Rebuild the Elasticsearch mention index from PostgreSQL';

    public function handle(RebuildMentionIndex $rebuild): int
    {
        try {
            $count = $rebuild->run();
        } catch (HttpClientException|RuntimeException $error) {
            $this->error($error->getMessage());

            return self::FAILURE;
        }

        $this->info("Indexed {$count} mentions.");

        return self::SUCCESS;
    }
}
