<?php

use Illuminate\Database\Migrations\Migration;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\Schema;

return new class extends Migration
{
    public function up(): void
    {
        Schema::table('report_snapshots', function (Blueprint $table): void {
            $table->date('report_day')->nullable();
        });

        Schema::table('mentions', function (Blueprint $table): void {
            $table->index(['workspace_id', 'published_at']);
        });
    }

    public function down(): void
    {
        Schema::table('mentions', function (Blueprint $table): void {
            $table->dropIndex(['workspace_id', 'published_at']);
        });

        Schema::table('report_snapshots', function (Blueprint $table): void {
            $table->dropColumn('report_day');
        });
    }
};
