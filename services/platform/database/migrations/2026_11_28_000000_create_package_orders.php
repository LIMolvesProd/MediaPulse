<?php

use Illuminate\Database\Migrations\Migration;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\Schema;

return new class extends Migration
{
    public function up(): void
    {
        Schema::create('package_orders', function (Blueprint $table): void {
            $table->uuid('id')->primary();
            $table->foreignId('workspace_id')->constrained()->cascadeOnDelete();
            $table->string('idempotency_key', 128);
            $table->string('package_code', 64);
            $table->unsignedBigInteger('price_kopecks');
            $table->unsignedInteger('report_count');
            $table->string('status', 16);
            $table->string('package_status', 16)->nullable();
            $table->uuid('payment_id')->nullable()->unique();
            $table->unique(['workspace_id', 'idempotency_key']);
        });

        DB::statement("CREATE UNIQUE INDEX package_orders_one_active ON package_orders (workspace_id) WHERE status IN ('created', 'processing')");

        Schema::create('package_order_operations', function (Blueprint $table): void {
            $table->foreignUuid('order_id')->constrained('package_orders')->cascadeOnDelete();
            $table->string('operation', 16);
            $table->string('idempotency_key', 128);
            $table->string('fingerprint', 64);
            $table->json('response');
            $table->primary(['order_id', 'operation', 'idempotency_key'], 'package_order_operations_key');
        });
    }

    public function down(): void
    {
        Schema::dropIfExists('package_order_operations');
        Schema::dropIfExists('package_orders');
    }
};
