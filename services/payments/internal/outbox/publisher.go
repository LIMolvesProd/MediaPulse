package outbox

import (
	"context"
	"log/slog"
	"time"

	"github.com/google/uuid"
)

type EventPublisher interface {
	Publish(ctx context.Context, records []Record) error
}

type Worker struct {
	store      Store
	publisher  EventPublisher
	workerID   string
	batchSize  int
	lockFor    time.Duration
	pollEvery  time.Duration
	log        *slog.Logger
}

func NewWorker(store Store, publisher EventPublisher, workerID string, batchSize int, lockFor, pollEvery time.Duration, log *slog.Logger) *Worker {
	if log == nil {
		log = slog.Default()
	}
	if batchSize <= 0 {
		batchSize = 50
	}
	if lockFor <= 0 {
		lockFor = 30 * time.Second
	}
	if pollEvery <= 0 {
		pollEvery = time.Second
	}
	if workerID == "" {
		workerID = "outbox-" + uuid.NewString()
	}
	return &Worker{
		store:     store,
		publisher: publisher,
		workerID:  workerID,
		batchSize: batchSize,
		lockFor:   lockFor,
		pollEvery: pollEvery,
		log:       log,
	}
}

func (w *Worker) Run(ctx context.Context) error {
	ticker := time.NewTicker(w.pollEvery)
	defer ticker.Stop()

	for {
		if err := w.Tick(ctx); err != nil {
			w.log.Warn("outbox publish tick failed", "error", err, "worker_id", w.workerID)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

func (w *Worker) Tick(ctx context.Context) error {
	records, err := w.store.ClaimBatch(ctx, w.workerID, w.batchSize, w.lockFor)
	if err != nil {
		return err
	}
	if len(records) == 0 {
		return nil
	}

	if err := w.publisher.Publish(ctx, records); err != nil {
		ids := recordIDs(records)
		_ = w.store.Release(ctx, ids)
		return err
	}

	ids := recordIDs(records)
	if err := w.store.MarkPublished(ctx, ids); err != nil {
		return err
	}
	w.log.Info("outbox events published", "count", len(records), "worker_id", w.workerID)
	return nil
}

func recordIDs(records []Record) []uuid.UUID {
	ids := make([]uuid.UUID, len(records))
	for i, rec := range records {
		ids[i] = rec.ID
	}
	return ids
}
