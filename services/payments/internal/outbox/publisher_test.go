package outbox

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

type memStore struct {
	claimed   []Record
	published []uuid.UUID
	released  []uuid.UUID
}

func (m *memStore) Insert(context.Context, Record) error { return nil }
func (m *memStore) ClaimBatch(context.Context, string, int, time.Duration) ([]Record, error) {
	out := m.claimed
	m.claimed = nil
	return out, nil
}
func (m *memStore) MarkPublished(_ context.Context, ids []uuid.UUID) error {
	m.published = append(m.published, ids...)
	return nil
}
func (m *memStore) Release(_ context.Context, ids []uuid.UUID) error {
	m.released = append(m.released, ids...)
	return nil
}

type memPublisher struct {
	err error
	got []Record
}

func (m *memPublisher) Publish(_ context.Context, records []Record) error {
	m.got = append(m.got, records...)
	return m.err
}

func TestWorkerTickPublishesAndMarks(t *testing.T) {
	id := uuid.New()
	store := &memStore{claimed: []Record{{ID: id, AggregateID: uuid.New(), Payload: []byte(`{}`)}}}
	pub := &memPublisher{}
	w := NewWorker(store, pub, "w1", 10, time.Second, time.Second, nil)

	if err := w.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(pub.got) != 1 || len(store.published) != 1 || store.published[0] != id {
		t.Fatalf("pub=%v published=%v", pub.got, store.published)
	}
}

func TestWorkerTickReleasesOnPublishError(t *testing.T) {
	id := uuid.New()
	store := &memStore{claimed: []Record{{ID: id}}}
	pub := &memPublisher{err: errors.New("broker down")}
	w := NewWorker(store, pub, "w1", 10, time.Second, time.Second, nil)

	if err := w.Tick(context.Background()); err == nil {
		t.Fatal("expected error")
	}
	if len(store.released) != 1 || store.released[0] != id || len(store.published) != 0 {
		t.Fatalf("released=%v published=%v", store.released, store.published)
	}
}
