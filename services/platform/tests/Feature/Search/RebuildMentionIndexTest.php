<?php

declare(strict_types=1);

namespace Tests\Feature\Search;

use Illuminate\Foundation\Testing\RefreshDatabase;
use Illuminate\Http\Client\Request;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\Http;
use Tests\TestCase;

final class RebuildMentionIndexTest extends TestCase
{
    use RefreshDatabase;

    public function test_reindex_builds_documents_and_upgrades_the_legacy_alias_after_bulk_succeeds(): void
    {
        $workspace = $this->seedMention();
        $mentionId = (int) DB::table('mentions')->where('workspace_id', $workspace)->value('id');
        $other = DB::table('workspaces')->insertGetId(['name' => 'Private']);
        $this->artisan('mentions:topic', ['workspace' => $workspace, 'name' => 'Opening', 'keywords' => ['OPENING']])
            ->assertSuccessful();
        $this->artisan('mentions:topic', ['workspace' => $other, 'name' => 'Private topic', 'keywords' => ['opening']])
            ->assertSuccessful();
        $topic = DB::table('monitoring_topics')->where('workspace_id', $workspace)->value('id');
        $bulk = null;

        Http::fake(function (Request $request) use (&$bulk) {
            if (str_ends_with($request->url(), '/_bulk')) {
                $bulk = $request->body();

                return Http::response(['errors' => false]);
            }
            if (str_ends_with($request->url(), '/_alias/platform-mentions')) {
                return Http::response(['platform-mentions-old' => ['aliases' => ['platform-mentions' => []]]]);
            }
            if (str_ends_with($request->url(), '/_alias/platform-mentions-write')) {
                return Http::response([], 404);
            }

            return Http::response(['acknowledged' => true]);
        });

        $this->artisan('mentions:reindex')->expectsOutput('Indexed 1 mentions.')->assertSuccessful();
        self::assertIsString($bulk);
        self::assertStringEndsWith("\n", $bulk);
        [$action, $document] = explode("\n", $bulk);
        self::assertSame(['index' => ['_id' => (string) $mentionId]], json_decode($action, true, flags: JSON_THROW_ON_ERROR));
        self::assertSame([
            'id' => $mentionId,
            'workspace_id' => $workspace,
            'source_key' => 'paged',
            'external_id' => 'post-42',
            'published_at' => '2026-11-24T09:00:00.000Z',
            'text' => 'Opening on Saturday',
            'topic_ids' => [(int) $topic],
        ], json_decode($document, true, flags: JSON_THROW_ON_ERROR));

        $requests = Http::recorded()->map(static fn (array $pair): Request => $pair[0])->all();
        $stagingIndex = basename($requests[0]->url());
        self::assertStringEndsWith("/{$stagingIndex}/_bulk", $requests[1]->url());
        self::assertStringEndsWith('/_refresh', $requests[4]->url());
        self::assertSame('', $requests[4]->body());
        self::assertStringEndsWith('/_aliases', $requests[5]->url());
        self::assertSame([
            ['remove' => ['index' => 'platform-mentions-old', 'alias' => 'platform-mentions', 'must_exist' => true]],
            ['add' => ['index' => $stagingIndex, 'alias' => 'platform-mentions', 'is_write_index' => false]],
            ['add' => ['index' => $stagingIndex, 'alias' => 'platform-mentions-write', 'is_write_index' => true]],
        ], $requests[5]->data()['actions']);
        self::assertSame('DELETE', $requests[6]->method());
        self::assertStringEndsWith('/platform-mentions-old', $requests[6]->url());
    }

    public function test_reindex_switches_both_existing_aliases_and_deletes_the_old_index_once(): void
    {
        $this->seedMention();
        Http::fake([
            '*/_alias/platform-mentions' => Http::response(['platform-mentions-old' => []]),
            '*/_alias/platform-mentions-write' => Http::response(['platform-mentions-old' => []]),
            '*/_bulk' => Http::response(['errors' => false]),
            '*' => Http::response(['acknowledged' => true]),
        ]);

        $this->artisan('mentions:reindex')->assertSuccessful();

        $switches = Http::recorded(static fn (Request $request): bool => str_ends_with($request->url(), '/_aliases'));
        self::assertCount(1, $switches);
        $actions = $switches->first()[0]->data()['actions'];
        self::assertSame(
            ['platform-mentions', 'platform-mentions-write'],
            array_column(array_column($actions, 'remove'), 'alias'),
        );
        self::assertSame($actions[2]['add']['index'], $actions[3]['add']['index']);
        self::assertCount(1, Http::recorded(static fn (Request $request): bool => $request->method() === 'DELETE'));
    }

    public function test_reindex_publishes_both_aliases_on_a_fresh_cluster(): void
    {
        Http::fake([
            '*/_alias/*' => Http::response([], 404),
            '*' => Http::response(['acknowledged' => true]),
        ]);

        $this->artisan('mentions:reindex')->assertSuccessful();

        Http::assertSent(static function (Request $request): bool {
            if (! str_ends_with($request->url(), '/_aliases')) {
                return false;
            }

            $actions = $request->data()['actions'];

            return count($actions) === 2
                && array_column(array_column($actions, 'add'), 'alias') === ['platform-mentions', 'platform-mentions-write'];
        });
        Http::assertNotSent(static fn (Request $request): bool => $request->method() === 'DELETE');
    }

    public function test_reindex_does_not_delete_any_index_if_alias_publication_is_unconfirmed(): void
    {
        Http::fake([
            '*/_alias/platform-mentions' => Http::response(['platform-mentions-old' => []]),
            '*/_alias/platform-mentions-write' => Http::response(['platform-mentions-old' => []]),
            '*/_aliases' => Http::response(['acknowledged' => false]),
            '*' => Http::response(['acknowledged' => true]),
        ]);

        $this->artisan('mentions:reindex')->assertFailed();

        Http::assertNotSent(static fn (Request $request): bool => $request->method() === 'DELETE');
    }

    public function test_bulk_item_errors_keep_the_active_alias_unchanged(): void
    {
        $this->seedMention();
        Http::fake(static fn (Request $request) => str_ends_with($request->url(), '/_bulk')
            ? Http::response(['errors' => true])
            : Http::response(['acknowledged' => true]));

        $this->artisan('mentions:reindex')->assertFailed();

        Http::assertNotSent(static fn (Request $request): bool => str_ends_with($request->url(), '/_aliases'));
        Http::assertSent(static fn (Request $request): bool => $request->method() === 'DELETE');
    }

    private function seedMention(): int
    {
        $workspace = DB::table('workspaces')->insertGetId(['name' => 'Newsroom']);
        DB::table('mentions')->insert([
            'workspace_id' => $workspace,
            'source_key' => 'paged',
            'external_id' => 'post-42',
            'version' => 1,
            'published_at' => '2026-11-24 12:00:00+03:00',
            'text' => 'Opening on Saturday',
        ]);

        return $workspace;
    }
}
