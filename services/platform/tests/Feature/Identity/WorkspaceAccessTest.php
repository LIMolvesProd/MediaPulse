<?php

namespace Tests\Feature\Identity;

use App\Models\User;
use App\Modules\Identity\Domain\Workspace;
use Illuminate\Foundation\Testing\RefreshDatabase;
use Tests\TestCase;

class WorkspaceAccessTest extends TestCase
{
    use RefreshDatabase;

    public function test_guest_is_redirected_to_login(): void
    {
        $workspace = Workspace::create(['name' => 'Newsroom']);

        $this->get("/workspaces/{$workspace->id}")->assertRedirect('/login');
    }

    public function test_outsider_cannot_open_an_existing_workspace(): void
    {
        $workspace = Workspace::create(['name' => 'Newsroom']);

        $this->actingAs(User::factory()->create())
            ->get("/workspaces/{$workspace->id}")
            ->assertForbidden();
    }

    public function test_member_can_open_their_workspace(): void
    {
        $user = User::factory()->create();
        $workspace = Workspace::create(['name' => 'Newsroom']);
        $workspace->members()->attach($user);

        $this->actingAs($user)
            ->get("/workspaces/{$workspace->id}")
            ->assertOk()
            ->assertSee('Newsroom');
    }

    public function test_workspace_list_only_shows_the_users_workspaces(): void
    {
        $user = User::factory()->create();
        $workspace = Workspace::create(['name' => 'Newsroom']);
        $workspace->members()->attach($user);
        Workspace::create(['name' => 'Private workspace']);

        $this->actingAs($user)
            ->get('/workspaces')
            ->assertOk()
            ->assertSee('Newsroom')
            ->assertDontSee('Private workspace');
    }
}
