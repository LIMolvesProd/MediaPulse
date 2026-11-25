package sources

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"mediapulse/tools/simulator/internal/scenarios"
)

func TestListPaged_ok(t *testing.T) {
	h := NewHandlers(NewStore(DefaultSeed()), scenarios.DefaultInMemory("ok"), nil)
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/sources/paged/mentions?page=1&limit=2", nil)
	h.ListPaged(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d", rr.Code)
	}
	var body PageResponse
	if err := json.NewDecoder(rr.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if len(body.Items) != 2 || body.NextPage == nil {
		t.Fatalf("body = %+v", body)
	}
}

func TestListPaged_scenarioUnavailable(t *testing.T) {
	h := NewHandlers(NewStore(DefaultSeed()), scenarios.DefaultInMemory("ok"), nil)
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/sources/paged/mentions?scenario=unavailable", nil)
	h.ListPaged(rr, req)
	if rr.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d", rr.Code)
	}
}

func TestListCursor_badLimit(t *testing.T) {
	h := NewHandlers(NewStore(DefaultSeed()), scenarios.DefaultInMemory("ok"), nil)
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/sources/cursor/mentions?limit=0", nil)
	h.ListCursor(rr, req)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("status = %d", rr.Code)
	}
}
