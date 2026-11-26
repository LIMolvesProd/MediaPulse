<?php

declare(strict_types=1);

namespace App\Console\Commands;

use Illuminate\Console\Command;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Str;

final class SaveMentionTopicCommand extends Command
{
    protected $signature = 'mentions:topic {workspace : Workspace ID} {name : Topic name} {keywords* : Keywords or phrases}';

    protected $description = 'Create or update keywords for a workspace mention topic';

    public function handle(): int
    {
        $workspace = filter_var($this->argument('workspace'), FILTER_VALIDATE_INT, ['options' => ['min_range' => 1]]);
        $name = trim((string) $this->argument('name'));
        $keywords = collect((array) $this->argument('keywords'))
            ->map(static fn (string $keyword): string => trim($keyword))
            ->filter(static fn (string $keyword): bool => $keyword !== '')
            ->unique()->values()->all();

        if ($workspace === false || $name === '' || Str::length($name) > 255 || $keywords === []
            || ! DB::table('workspaces')->where('id', $workspace)->exists()) {
            $this->error('Provide an existing workspace, a topic name and at least one keyword.');

            return self::FAILURE;
        }

        DB::table('monitoring_topics')->upsert([
            'workspace_id' => $workspace,
            'name' => $name,
            'keywords' => json_encode($keywords, JSON_THROW_ON_ERROR),
        ], ['workspace_id', 'name'], ['keywords']);

        $this->info('Topic saved. Run mentions:reindex to update search results.');

        return self::SUCCESS;
    }
}
