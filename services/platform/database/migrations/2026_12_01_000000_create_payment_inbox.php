<?php

declare(strict_types=1);

use Illuminate\Database\Migrations\Migration;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\Schema;

return new class extends Migration
{
    public function up(): void
    {
        Schema::create('payment_inbox', function (Blueprint $table): void {
            $table->uuid('event_id')->primary();
            $table->uuid('payment_id');
            $table->uuid('order_id');
            $table->string('outcome', 24);
            $table->timestampTz('received_at')->useCurrent();
        });

        Schema::table('package_orders', function (Blueprint $table): void {
            $table->string('observed_payment_state', 16)->nullable();
            $table->string('payment_event_at', 30)->nullable();
        });
    }

    public function down(): void
    {
        Schema::table('package_orders', function (Blueprint $table): void {
            $table->dropColumn(['observed_payment_state', 'payment_event_at']);
        });
        Schema::dropIfExists('payment_inbox');
    }
};
