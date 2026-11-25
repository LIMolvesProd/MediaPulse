<?php

use Illuminate\Database\Migrations\Migration;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\Schema;

return new class extends Migration
{
    public function up(): void
    {
        Schema::create('mentions', function (Blueprint $table): void {
            $table->id();
            $table->foreignId('workspace_id')->constrained()->cascadeOnDelete();
            $table->text('source_key');
            $table->text('external_id');
            $table->unsignedBigInteger('version');
            $table->timestampTz('published_at', 6);
            $table->text('text');
            $table->unique(['workspace_id', 'source_key', 'external_id']);
        });

        Schema::create('mention_checkpoints', function (Blueprint $table): void {
            $table->foreignId('workspace_id')->constrained()->cascadeOnDelete();
            $table->text('source_key');
            $table->text('continuation')->nullable();
            $table->unsignedBigInteger('revision');
            $table->primary(['workspace_id', 'source_key']);
        });
    }

    public function down(): void
    {
        Schema::dropIfExists('mention_checkpoints');
        Schema::dropIfExists('mentions');
    }
};
