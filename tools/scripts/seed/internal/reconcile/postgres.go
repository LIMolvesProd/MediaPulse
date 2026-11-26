package reconcile

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"mediapulse/tools/scripts/seed/internal/dataset"
)

// FromPostgres loads mention aggregates for one workspace from Platform DB.
func FromPostgres(ctx context.Context, dsn string, workspaceID int) (dataset.Actual, error) {
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return dataset.Actual{}, fmt.Errorf("connect: %w", err)
	}
	defer pool.Close()

	var total int
	if err := pool.QueryRow(ctx, `
		SELECT COUNT(*)::int
		FROM mentions
		WHERE workspace_id = $1
	`, workspaceID).Scan(&total); err != nil {
		return dataset.Actual{}, fmt.Errorf("count mentions: %w", err)
	}

	var unique int
	if err := pool.QueryRow(ctx, `
		SELECT COUNT(*)::int FROM (
			SELECT 1
			FROM mentions
			WHERE workspace_id = $1
			GROUP BY source_key, external_id
		) AS keys
	`, workspaceID).Scan(&unique); err != nil {
		return dataset.Actual{}, fmt.Errorf("count unique keys: %w", err)
	}

	rows, err := pool.Query(ctx, `
		SELECT source_key, COUNT(*)::int
		FROM mentions
		WHERE workspace_id = $1
		GROUP BY source_key
		ORDER BY source_key
	`, workspaceID)
	if err != nil {
		return dataset.Actual{}, fmt.Errorf("aggregate by source: %w", err)
	}
	defer rows.Close()

	bySource := map[string]int{}
	for rows.Next() {
		var source string
		var count int
		if err := rows.Scan(&source, &count); err != nil {
			return dataset.Actual{}, err
		}
		bySource[source] = count
	}
	if err := rows.Err(); err != nil {
		return dataset.Actual{}, err
	}

	return dataset.Actual{
		TotalMentions: total,
		UniqueKeys:    unique,
		BySource:      bySource,
	}, nil
}
