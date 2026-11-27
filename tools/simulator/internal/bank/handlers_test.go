package bank

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHandlersAuthorizeAndGet(t *testing.T) {
	svc := NewService(NewMemoryStore())
	_ = svc.EnsureSeedAccount(t.Context(), "acct-demo", 1_000_000)
	h := NewHandlers(svc)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /bank/accounts/{account_id}", h.GetAccount)
	mux.HandleFunc("POST /bank/authorize", h.Authorize)
	mux.HandleFunc("GET /bank/operations/{operation_id}", h.GetOperation)

	body := `{"account_id":"acct-demo","amount_kopecks":50000,"currency":"RUB"}`
	req := httptest.NewRequest(http.MethodPost, "/bank/authorize", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "pay-1")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("authorize status=%d body=%s", rec.Code, rec.Body.String())
	}
	var op OperationDTO
	if err := json.Unmarshal(rec.Body.Bytes(), &op); err != nil {
		t.Fatal(err)
	}
	if op.Status != StatusSucceeded || op.Type != TypeAuthorize {
		t.Fatalf("op=%+v", op)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/bank/accounts/acct-demo", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("account status=%d", rec.Code)
	}
	var acc Account
	_ = json.Unmarshal(rec.Body.Bytes(), &acc)
	if acc.AvailableKopecks != 950_000 || acc.HeldKopecks != 50_000 {
		t.Fatalf("acc=%+v", acc)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/bank/operations/"+op.OperationID, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("get op status=%d", rec.Code)
	}
}

func TestHandlersMissingIdempotencyKey(t *testing.T) {
	h := NewHandlers(NewService(NewMemoryStore()))
	req := httptest.NewRequest(http.MethodPost, "/bank/authorize", bytes.NewBufferString(`{}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.Authorize(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d", rec.Code)
	}
}
