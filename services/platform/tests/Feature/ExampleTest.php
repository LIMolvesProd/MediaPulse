<?php

namespace Tests\Feature;

// use Illuminate\Foundation\Testing\RefreshDatabase;
use Tests\TestCase;

class ExampleTest extends TestCase
{
    /**
     * A basic test example.
     */
    public function test_the_entry_point_redirects_to_workspaces(): void
    {
        $response = $this->get('/');

        $response->assertRedirect('/workspaces');
    }
}
