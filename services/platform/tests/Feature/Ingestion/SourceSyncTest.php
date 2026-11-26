<?php

declare(strict_types=1);

namespace Tests\Feature\Ingestion;

use Illuminate\Foundation\Testing\RefreshDatabase;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\Http;
use Tests\TestCase;

final class SourceSyncTest extends TestCase
{
    use RefreshDatabase;

    public function test_it_resumes_from_the_last_saved_page_and_updates_without_duplicates(): void
    {
        $workspace = DB::table('workspaces')->insertGetId(['name' => 'Newsroom']);
        config(['ingestion.simulator_url' => 'http://simulator']);
        $responses = Http::sequence()
            ->push(['items' => [self::publication(1, 'Original')], 'next_page' => 2])
            ->pushStatus(503)
            ->push(['items' => [self::publication(2, 'Edited')], 'next_page' => null]);
        Http::fake(['http://simulator/sources/paged/mentions*' => $responses]);

        $this->artisan('mentions:sync', ['workspace' => $workspace, 'source' => 'paged', '--now' => true])->assertFailed();

        $this->assertDatabaseHas('mentions', ['workspace_id' => $workspace, 'version' => 1]);
        $this->assertDatabaseHas('mention_checkpoints', [
            'workspace_id' => $workspace,
            'source_key' => 'paged',
            'continuation' => '2',
        ]);

        $this->artisan('mentions:sync', ['workspace' => $workspace, 'source' => 'paged', '--now' => true])->assertSuccessful();

        $this->assertDatabaseCount('mentions', 1);
        $this->assertDatabaseHas('mentions', [
            'workspace_id' => $workspace,
            'source_key' => 'paged',
            'external_id' => 'post-42',
            'version' => 2,
            'text' => 'Edited',
        ]);
        $this->assertDatabaseHas('mention_checkpoints', [
            'workspace_id' => $workspace,
            'source_key' => 'paged',
            'continuation' => null,
        ]);
        self::assertSame(
            ['page=1&limit=20', 'page=2&limit=20', 'page=2&limit=20'],
            Http::recorded()->map(static fn (array $entry): string => (string) parse_url($entry[0]->url(), PHP_URL_QUERY))->all(),
        );
    }

    public function test_cursor_continues_and_a_second_scan_leaves_newer_versions_intact(): void
    {
        $workspace = DB::table('workspaces')->insertGetId(['name' => 'Newsroom']);
        config(['ingestion.simulator_url' => 'http://simulator']);
        $responses = Http::sequence()
            ->push(['items' => [self::publication(2, 'Edited')], 'next_cursor' => 'batch-1-token'])
            ->push(['items' => [self::publication(1, 'Original')], 'next_cursor' => null])
            ->push(['items' => [self::publication(2, 'Edited')], 'next_cursor' => null]);
        Http::fake(['http://simulator/sources/cursor/mentions*' => $responses]);

        $this->artisan('mentions:sync', ['workspace' => $workspace, 'source' => 'cursor', '--now' => true])->assertSuccessful();
        $id = DB::table('mentions')->value('id');
        $this->artisan('mentions:sync', ['workspace' => $workspace, 'source' => 'cursor', '--now' => true])->assertSuccessful();

        $this->assertDatabaseCount('mentions', 1);
        $this->assertDatabaseHas('mentions', ['id' => $id, 'source_key' => 'cursor', 'version' => 2, 'text' => 'Edited']);
        self::assertSame(
            ['limit=20', 'cursor=batch-1-token&limit=20', 'limit=20'],
            Http::recorded()->map(static fn (array $entry): string => (string) parse_url($entry[0]->url(), PHP_URL_QUERY))->all(),
        );
    }

    public function test_a_conflict_rolls_back_the_whole_page_and_keeps_the_checkpoint(): void
    {
        $workspace = DB::table('workspaces')->insertGetId(['name' => 'Newsroom']);
        config(['ingestion.simulator_url' => 'http://simulator']);
        $responses = Http::sequence()
            ->push(['items' => [self::publication(2, 'Edited')], 'next_page' => 2])
            ->push([
                'items' => [
                    ['external_id' => 'post-43'] + self::publication(1, 'A new publication'),
                    self::publication(2, 'Conflicting text'),
                ],
                'next_page' => 3,
            ]);
        Http::fake(['http://simulator/sources/paged/mentions*' => $responses]);

        $this->artisan('mentions:sync', ['workspace' => $workspace, 'source' => 'paged', '--now' => true])->assertFailed();

        $this->assertDatabaseCount('mentions', 1);
        $this->assertDatabaseHas('mentions', ['version' => 2, 'text' => 'Edited']);
        $this->assertDatabaseHas('mention_checkpoints', [
            'workspace_id' => $workspace,
            'source_key' => 'paged',
            'continuation' => '2',
            'revision' => 1,
        ]);
    }

    public function test_an_outdated_run_cannot_overwrite_a_newer_checkpoint(): void
    {
        $workspace = DB::table('workspaces')->insertGetId(['name' => 'Newsroom']);
        config(['ingestion.simulator_url' => 'http://simulator']);
        Http::fake(function () use ($workspace) {
            DB::table('mention_checkpoints')->insert([
                'workspace_id' => $workspace,
                'source_key' => 'paged',
                'continuation' => '3',
                'revision' => 2,
            ]);

            return Http::response(['items' => [self::publication(1, 'Original')], 'next_page' => 2]);
        });

        $this->artisan('mentions:sync', ['workspace' => $workspace, 'source' => 'paged', '--now' => true])->assertFailed();

        $this->assertDatabaseCount('mentions', 0);
        $this->assertDatabaseHas('mention_checkpoints', ['workspace_id' => $workspace, 'continuation' => '3', 'revision' => 2]);
    }

    /** @return array{external_id: string, version: int, published_at: string, text: string} */
    private static function publication(int $version, string $text): array
    {
        return [
            'external_id' => 'post-42',
            'version' => $version,
            'published_at' => '2026-11-24T12:00:00+03:00',
            'text' => $text,
        ];
    }
}
