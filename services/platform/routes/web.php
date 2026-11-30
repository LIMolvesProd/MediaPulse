<?php

use App\Modules\Identity\Presentation\SessionController;
use App\Modules\Identity\Presentation\WorkspaceController;
use App\Modules\Purchases\Presentation\PackageOrdersController;
use App\Modules\Purchases\Presentation\ReportPackageCheckoutController;
use App\Modules\Reporting\Presentation\WorkspaceReportsController;
use App\Modules\Search\Presentation\MentionSearchController;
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
    Route::get('/workspaces/{workspace}/packages', [PackageOrdersController::class, 'catalog'])->can('view', 'workspace');
    Route::post('/workspaces/{workspace}/orders', [PackageOrdersController::class, 'create'])->can('view', 'workspace');
    Route::prefix('/workspaces/{workspace}/purchase')->name('workspaces.purchase.')
        ->can('view', 'workspace')
        ->controller(ReportPackageCheckoutController::class)
        ->group(function () {
            Route::get('/', 'index')->name('index');
            Route::post('/', 'store')->name('store');
            Route::get('/{order}', 'show')->whereUuid('order')->name('show');
            Route::post('/{order}/retry', 'retry')->whereUuid('order')->name('retry');
        });
    Route::get('/workspaces/{workspace}/mentions', MentionSearchController::class)
        ->can('view', 'workspace')
        ->name('workspaces.mentions.index');
    Route::prefix('/workspaces/{workspace}/reports')->name('workspaces.reports.')
        ->can('view', 'workspace')
        ->group(function () {
            Route::get('/', [WorkspaceReportsController::class, 'index'])->name('index');
            Route::post('/', [WorkspaceReportsController::class, 'store'])->name('store');
            Route::get('/{report}/{format}', [WorkspaceReportsController::class, 'download'])
                ->whereUuid('report')->whereIn('format', ['html', 'csv'])
                ->name('download');
        });
});
