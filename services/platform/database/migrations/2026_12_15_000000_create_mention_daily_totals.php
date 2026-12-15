<?php

use Illuminate\Database\Migrations\Migration;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\Schema;

return new class extends Migration
{
    public function up(): void
    {
        Schema::create('mention_daily_totals', function (Blueprint $table): void {
            $table->foreignId('workspace_id')->constrained()->cascadeOnDelete();
            $table->date('day')->index();
            $table->unsignedBigInteger('revision')->default(1);
            $table->unsignedBigInteger('built_revision')->nullable();
            $table->json('by_source')->nullable();
            $table->primary(['workspace_id', 'day']);
        });
    }

    public function down(): void
    {
        Schema::dropIfExists('mention_daily_totals');
    }
};
