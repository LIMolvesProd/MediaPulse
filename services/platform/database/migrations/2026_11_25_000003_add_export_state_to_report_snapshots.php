<?php

use Illuminate\Database\Migrations\Migration;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\Schema;

return new class extends Migration
{
    public function up(): void
    {
        Schema::table('report_snapshots', function (Blueprint $table): void {
            $table->json('summary')->nullable()->change();
            $table->string('status', 16)->default('ready');
            $table->uuid('export_key')->nullable();
        });
    }

    public function down(): void
    {
        DB::table('report_snapshots')->whereNull('summary')->update(['summary' => '{}']);

        Schema::table('report_snapshots', function (Blueprint $table): void {
            $table->json('summary')->nullable(false)->change();
            $table->dropColumn(['status', 'export_key']);
        });
    }
};
