<?php

use App\Modules\Identity\Presentation\SessionController;
use App\Modules\Identity\Presentation\WorkspaceController;
use Illuminate\Support\Facades\Route;

Route::redirect('/', '/workspaces');

Route::middleware('guest')->group(function () {
    Route::get('/login', [SessionController::class, 'create'])->name('login');
    Route::post('/login', [SessionController::class, 'store'])
        ->middleware('throttle:6,1')
        ->name('login.store');
});

Route::middleware('auth')->group(function () {
    Route::post('/logout', [SessionController::class, 'destroy'])->name('logout');
    Route::get('/workspaces', [WorkspaceController::class, 'index'])->name('workspaces.index');
    Route::get('/workspaces/{workspace}', [WorkspaceController::class, 'show'])
        ->can('view', 'workspace')
        ->name('workspaces.show');
});
