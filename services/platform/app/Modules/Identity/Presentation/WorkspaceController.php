<?php

namespace App\Modules\Identity\Presentation;

use App\Modules\Identity\Domain\Workspace;
use Illuminate\Http\Request;
use Illuminate\View\View;

class WorkspaceController
{
    public function index(Request $request): View
    {
        return view('identity.workspaces.index', [
            'workspaces' => $request->user()->workspaces()->orderBy('name')->get(),
        ]);
    }

    public function show(Workspace $workspace): View
    {
        return view('identity.workspaces.show', ['workspace' => $workspace]);
    }
}
