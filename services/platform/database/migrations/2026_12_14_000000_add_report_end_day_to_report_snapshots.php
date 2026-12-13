<?php

use Illuminate\Database\Migrations\Migration;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\Schema;

return new class extends Migration
{
    public function up(): void
    {
        Schema::table('report_snapshots', function (Blueprint $table): void {
            $table->date('report_end_day')->nullable();
        });
    }

    public function down(): void
    {
        Schema::table('report_snapshots', function (Blueprint $table): void {
            $table->dropColumn('report_end_day');
        });
    }
};
