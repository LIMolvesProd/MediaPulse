package telemetry

import (
	"context"
	"log/slog"

	"github.com/google/uuid"
)

type ctxKey string

const CorrelationIDKey ctxKey = "correlation_id"
const CorrelationIDHeader = "X-Correlation-ID"

func CorrelationIDFromContext(ctx context.Context) string {
	id, _ := ctx.Value(CorrelationIDKey).(string)
	return id
}

func WithCorrelationID(ctx context.Context, id string) context.Context {
	if id == "" {
		id = uuid.NewString()
	}
	return context.WithValue(ctx, CorrelationIDKey, id)
}

func LoggerWithCorrelation(logger *slog.Logger, ctx context.Context) *slog.Logger {
	id := CorrelationIDFromContext(ctx)
	if id == "" {
		return logger
	}
	return logger.With("correlation_id", id)
}
