<?php

declare(strict_types=1);

namespace Tests\Feature\Ingestion;

use Illuminate\Foundation\Testing\RefreshDatabase;
use Illuminate\Support\Facades\DB;
use Tests\TestCase;

final class SimulatorWebhookTest extends TestCase
{
    use RefreshDatabase;

    public function test_it_accepts_webhook_replays_and_preserves_each_workspaces_own_record(): void
    {
        $first = DB::table('workspaces')->insertGetId(['name' => 'Newsroom']);
        $second = DB::table('workspaces')->insertGetId(['name' => 'Research']);
        config(['ingestion.webhook_workspace_id' => $first, 'ingestion.webhook_token' => 'test-token']);
        $this->withHeaders(['Authorization' => 'Basic '.base64_encode('simulator:test-token')]);
        $publication = [
            'external_id' => 'post-7',
            'version' => 2,
            'published_at' => '2026-11-24T12:00:00.123456+03:00',
            'text' => 'Edited',
        ];

        $this->postJson('/internal/sources/webhook', $publication)->assertNoContent();
        $equivalent = ['published_at' => '2026-11-24T09:00:00.123456Z'] + $publication;
        $this->postJson('/internal/sources/webhook', $equivalent)->assertNoContent();
        $this->postJson('/internal/sources/webhook', ['version' => 1, 'text' => 'Old'] + $publication)->assertNoContent();
        $this->postJson('/internal/sources/webhook', ['text' => 'Conflict'] + $publication)
            ->assertConflict()
            ->assertJsonPath('code', 'version_conflict');
        $this->postJson('/internal/sources/webhook', ['version' => '2'] + $publication)
            ->assertBadRequest()
            ->assertJsonPath('code', 'invalid_request');

        config(['ingestion.webhook_workspace_id' => $second]);
        $this->postJson('/internal/sources/webhook', ['version' => 1, 'text' => 'Other workspace'] + $publication)
            ->assertNoContent();

        $this->assertDatabaseCount('mentions', 2);
        $this->assertDatabaseCount('mention_checkpoints', 0);
        $this->assertDatabaseHas('mentions', ['workspace_id' => $first, 'source_key' => 'webhook', 'version' => 2, 'text' => 'Edited']);
        $this->assertDatabaseHas('mentions', ['workspace_id' => $second, 'source_key' => 'webhook', 'version' => 1]);
    }

    public function test_it_rejects_an_unconfigured_or_unauthenticated_webhook(): void
    {
        $this->postJson('/internal/sources/webhook', [])->assertNotFound();

        config(['ingestion.webhook_token' => 'test-token']);
        $this->postJson('/internal/sources/webhook', [])->assertNotFound();

        $this->withHeaders(['Authorization' => 'Basic '.base64_encode('simulator:test-token')])
            ->postJson('/internal/sources/webhook', [])
            ->assertServiceUnavailable()
            ->assertJsonPath('code', 'temporarily_unavailable');
        $this->assertDatabaseCount('mentions', 0);
    }
}
