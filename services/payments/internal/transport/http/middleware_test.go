package http

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"mediapulse/services/payments/internal/telemetry"
)

func TestCorrelationID_generatesAndEchoes(t *testing.T) {
	var got string
	h := CorrelationID(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = telemetry.CorrelationIDFromContext(r.Context())
		w.WriteHeader(http.StatusNoContent)
	}))

	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/health", nil))

	if got == "" {
		t.Fatal("expected generated correlation id in context")
	}
	if rr.Header().Get(telemetry.CorrelationIDHeader) != got {
		t.Fatalf("response header = %q, want %q", rr.Header().Get(telemetry.CorrelationIDHeader), got)
	}
}

func TestCorrelationID_preservesIncoming(t *testing.T) {
	var got string
	h := CorrelationID(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = telemetry.CorrelationIDFromContext(r.Context())
		w.WriteHeader(http.StatusNoContent)
	}))

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	req.Header.Set(telemetry.CorrelationIDHeader, "demo-123")

	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)

	if got != "demo-123" {
		t.Fatalf("context id = %q, want demo-123", got)
	}
}
