package bank

import (
	"testing"
	"time"
)

func TestBreakerOpensAndHalfOpens(t *testing.T) {
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	b := NewBreaker(2, 1, time.Second)
	b.now = func() time.Time { return now }

	if err := b.Allow(); err != nil {
		t.Fatal(err)
	}
	b.Failure()
	if err := b.Allow(); err != nil {
		t.Fatal(err)
	}
	b.Failure()
	if err := b.Allow(); err != ErrCircuitOpen {
		t.Fatalf("want open, got %v", err)
	}

	now = now.Add(2 * time.Second)
	if err := b.Allow(); err != nil {
		t.Fatalf("half-open allow: %v", err)
	}
	b.Success()
	if b.State() != BreakerClosed {
		t.Fatalf("state=%v", b.State())
	}
}
