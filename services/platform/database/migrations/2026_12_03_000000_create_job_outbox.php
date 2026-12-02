<?php

declare(strict_types=1);

use Illuminate\Database\Migrations\Migration;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\Schema;

return new class extends Migration
{
    public function up(): void
    {
        Schema::create('job_outbox', function (Blueprint $table): void {
            $table->uuid('id')->primary();
            $table->foreignId('workspace_id')->constrained()->cascadeOnDelete();
            $table->string('kind', 16);
            $table->uuid('report_id')->nullable();
            $table->string('source_key', 32)->nullable();
            $table->uuid('replay_of')->nullable()->unique();
            $table->timestampTz('published_at')->nullable();
            $table->timestampTz('completed_at')->nullable();
            $table->timestampTz('failed_at')->nullable();
            $table->timestampTz('created_at')->useCurrent();
            $table->index(['published_at', 'created_at', 'id']);
        });
    }

    public function down(): void
    {
        Schema::dropIfExists('job_outbox');
    }
};
