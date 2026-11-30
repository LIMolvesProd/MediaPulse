<?php

declare(strict_types=1);

use Illuminate\Database\Migrations\Migration;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\Schema;

return new class extends Migration
{
    public function up(): void
    {
        if (Schema::hasColumn('report_snapshots', 'quota_source')) {
            return;
        }

        DB::transaction(function (): void {
            Schema::table('report_snapshots', function (Blueprint $table): void {
                $table->string('quota_source', 16)->default('exempt');
                $table->index(['workspace_id', 'quota_source', 'status']);
            });

            DB::update(<<<'SQL'
                UPDATE report_snapshots
                SET quota_source = 'free'
                WHERE id IN (
                    SELECT id
                    FROM (
                        SELECT id, ROW_NUMBER() OVER (PARTITION BY workspace_id ORDER BY created_at, id) AS position
                        FROM report_snapshots
                        WHERE status = 'ready'
                    ) AS ready_reports
                    WHERE position <= 2
                )
                SQL);
        });
    }

    public function down(): void
    {
        Schema::table('report_snapshots', function (Blueprint $table): void {
            $table->dropIndex(['workspace_id', 'quota_source', 'status']);
            $table->dropColumn('quota_source');
        });
    }
};
