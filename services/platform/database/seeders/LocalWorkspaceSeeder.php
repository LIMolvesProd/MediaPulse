<?php

declare(strict_types=1);

namespace Database\Seeders;

use App\Models\User;
use App\Modules\Identity\Domain\Workspace;
use Illuminate\Database\Seeder;
use Illuminate\Support\Facades\DB;
use RuntimeException;

final class LocalWorkspaceSeeder extends Seeder
{
    public function run(): void
    {
        if (! app()->isLocal()) {
            throw new RuntimeException('The local workspace seeder requires APP_ENV=local.');
        }

        DB::transaction(function (): void {
            $user = User::firstOrCreate(['email' => 'demo@mediapulse.test'], [
                'name' => 'MediaPulse demo',
                'password' => 'mediapulse-local',
            ]);
            $workspace = Workspace::firstOrCreate(['name' => 'MediaPulse demo']);
            $workspace->members()->syncWithoutDetaching([$user->id]);
        });
    }
}
