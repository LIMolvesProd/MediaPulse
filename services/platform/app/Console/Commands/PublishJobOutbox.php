<?php

declare(strict_types=1);

namespace App\Console\Commands;

use App\Modules\Messaging\Application\JobOutbox;
use Illuminate\Console\Command;

final class PublishJobOutbox extends Command
{
    protected $signature = 'jobs:publish-outbox {--once : Publish currently pending jobs and exit}';

    protected $description = 'Publish committed Platform jobs to RabbitMQ';

    public function handle(JobOutbox $outbox): int
    {
        $stopping = false;
        if (extension_loaded('pcntl')) {
            $this->trap([SIGTERM, SIGINT], static function () use (&$stopping): void {
                $stopping = true;
            });
        }

        while (! $stopping) {
            if ($outbox->publishNext()) {
                continue;
            }
            if ($this->option('once')) {
                break;
            }

            usleep(250_000);
        }

        return self::SUCCESS;
    }
}
