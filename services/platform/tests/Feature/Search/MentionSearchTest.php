<?php

declare(strict_types=1);

namespace Tests\Feature\Search;

use App\Models\User;
use App\Modules\Identity\Domain\Workspace;
use Illuminate\Foundation\Testing\RefreshDatabase;
use Illuminate\Http\Client\Request;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\Http;
use Tests\TestCase;

final class MentionSearchTest extends TestCase
{
    use RefreshDatabase;

    public function test_a_member_can_search_with_all_filters(): void
    {
        $user = User::factory()->create();
        $workspace = Workspace::create(['name' => 'Newsroom']);
        $workspace->members()->attach($user);
        $topic = DB::table('monitoring_topics')->insertGetId([
            'workspace_id' => $workspace->id,
            'name' => 'Opening',
            'keywords' => '["opening"]',
        ]);
        Http::fake(['*/platform-mentions/_search' => Http::response([
            'hits' => ['hits' => [['_source' => [
                'external_id' => 'post-42',
                'source_key' => 'paged',
                'published_at' => '2026-11-24T09:00:00.000+00:00',
                'text' => 'Opening on Saturday',
            ]]]],
        ])]);

        $filters = http_build_query([
            'q' => 'opening',
            'source' => 'paged',
            'from' => '2026-11-24',
            'to' => '2026-11-25',
            'topic' => $topic,
        ]);
        $this->actingAs($user)
            ->get("/workspaces/{$workspace->id}/mentions?{$filters}")
            ->assertOk()
            ->assertSee('Opening on Saturday');

        Http::assertSent(static function (Request $request) use ($workspace, $topic): bool {
            $query = $request->data()['query']['bool'];
            self::assertContains(['term' => ['workspace_id' => $workspace->id]], $query['filter']);
            self::assertContains(['term' => ['source_key' => 'paged']], $query['filter']);
            self::assertContains(['term' => ['topic_ids' => $topic]], $query['filter']);
            self::assertContains(['range' => ['published_at' => [
                'gte' => '2026-11-24T00:00:00Z',
                'lt' => '2026-11-26T00:00:00Z',
            ]]], $query['filter']);
            self::assertSame('opening', $query['must'][0]['match']['text']['query']);

            return true;
        });
    }

    public function test_an_outsider_cannot_search_and_a_member_cannot_filter_by_another_workspaces_topic(): void
    {
        $user = User::factory()->create();
        $workspace = Workspace::create(['name' => 'Newsroom']);
        $other = Workspace::create(['name' => 'Private']);
        $workspace->members()->attach($user);
        $topic = DB::table('monitoring_topics')->insertGetId([
            'workspace_id' => $other->id,
            'name' => 'Private topic',
            'keywords' => '["private"]',
        ]);
        Http::fake();

        $this->actingAs($user)->get("/workspaces/{$other->id}/mentions")->assertForbidden();
        $this->getJson("/workspaces/{$workspace->id}/mentions?topic={$topic}")
            ->assertUnprocessable()->assertJsonValidationErrors('topic');
        $this->getJson("/workspaces/{$workspace->id}/mentions?from=2026-11-26&to=2026-11-25")
            ->assertUnprocessable()->assertJsonValidationErrors('to');
        Http::assertNothingSent();
    }

    public function test_search_only_restricts_to_workspace_when_no_filters_are_selected(): void
    {
        $user = User::factory()->create();
        $workspace = Workspace::create(['name' => 'Newsroom']);
        $workspace->members()->attach($user);
        Http::fake(['*/platform-mentions/_search' => Http::response(['hits' => ['hits' => []]])]);

        $this->actingAs($user)->get("/workspaces/{$workspace->id}/mentions")
            ->assertOk()->assertSee('Упоминания не найдены');

        Http::assertSent(static function (Request $request) use ($workspace): bool {
            return $request->data()['query']['bool'] === ['filter' => [['term' => ['workspace_id' => $workspace->id]]]];
        });
    }
}
