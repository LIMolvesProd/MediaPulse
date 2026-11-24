<?php

namespace App\Modules\Identity\Domain;

use App\Models\User;

class WorkspacePolicy
{
    public function view(User $user, Workspace $workspace): bool
    {
        return $user->workspaces()->whereKey($workspace->getKey())->exists();
    }
}
