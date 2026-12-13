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

func TestDroppedResponseIsVisibleByIdempotencyKey(t *testing.T) {
	svc := NewService(NewMemoryStore())
	_ = svc.EnsureSeedAccount(t.Context(), "acct-demo", 100_000)
	h := NewHandlers(svc)
	mux := http.NewServeMux()
	mux.HandleFunc("POST /bank/authorize", h.Authorize)
	mux.HandleFunc("GET /bank/operations", h.GetByIdempotencyKey)
	mux.HandleFunc("POST /bank/refund", h.Refund)
	mux.HandleFunc("POST /bank/capture", h.Capture)

	body := `{"account_id":"acct-demo","amount_kopecks":10000,"currency":"RUB"}`
	req := httptest.NewRequest(http.MethodPost, "/bank/authorize", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "auth-1")
	req.Header.Set("X-Bank-Fault", "drop_response")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("dropped status=%d", rec.Code)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/bank/operations?idempotency_key=auth-1", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("lookup status=%d body=%s", rec.Code, rec.Body.String())
	}
	var op OperationDTO
	if err := json.Unmarshal(rec.Body.Bytes(), &op); err != nil {
		t.Fatal(err)
	}

	req = httptest.NewRequest(http.MethodPost, "/bank/authorize", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "auth-1")
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("replay status=%d", rec.Code)
	}
	var replay OperationDTO
	_ = json.Unmarshal(rec.Body.Bytes(), &replay)
	if replay.OperationID != op.OperationID {
		t.Fatalf("replay id=%s want %s", replay.OperationID, op.OperationID)
	}
	acc, _ := svc.GetAccount(t.Context(), "acct-demo")
	if acc.HeldKopecks != 10_000 || acc.AvailableKopecks != 90_000 {
		t.Fatalf("balances=%+v", acc)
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
