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

    public function test_reindex_builds_documents_and_switches_the_alias_after_bulk_succeeds(): void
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
        self::assertStringEndsWith('/_bulk', $requests[1]->url());
        self::assertStringEndsWith('/_refresh', $requests[3]->url());
        self::assertSame('', $requests[3]->body());
        self::assertStringEndsWith('/_aliases', $requests[4]->url());
        self::assertSame('platform-mentions-old', $requests[4]->data()['actions'][0]['remove']['index']);
        self::assertSame('platform-mentions', $requests[4]->data()['actions'][1]['add']['alias']);
        self::assertSame('DELETE', $requests[5]->method());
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
