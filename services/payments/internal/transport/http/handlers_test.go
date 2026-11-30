package http

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	"mediapulse/services/payments/internal/payment/application"
	"mediapulse/services/payments/internal/payment/domain"
)

func TestReady_withoutDB(t *testing.T) {
	h := NewHandlers(nil, nil)

	rr := httptest.NewRecorder()
	h.Ready(rr, httptest.NewRequest(http.MethodGet, "/ready", nil))

	if rr.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", rr.Code)
	}

	var body map[string]string
	if err := json.NewDecoder(rr.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body["status"] != "not_ready" {
		t.Fatalf("status field = %q", body["status"])
	}
}

func TestReady_dbOk(t *testing.T) {
	h := NewHandlers(func(ctx context.Context) error { return nil }, nil)

	rr := httptest.NewRecorder()
	h.Ready(rr, httptest.NewRequest(http.MethodGet, "/ready", nil))

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rr.Code)
	}
}

func TestReady_dbFail(t *testing.T) {
	h := NewHandlers(func(ctx context.Context) error {
		return errors.New("down")
	}, nil)

	rr := httptest.NewRecorder()
	h.Ready(rr, httptest.NewRequest(http.MethodGet, "/ready", nil))

	if rr.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", rr.Code)
	}
}

func TestCreateAndGetPaymentHTTP(t *testing.T) {
	repo := &recordingRepo{byKey: map[string]domain.Payment{}, byOrder: map[uuid.UUID]domain.Payment{}}
	svc := application.NewService(repo, nil, nil)
	h := NewHandlers(func(context.Context) error { return nil }, svc)

	mux := http.NewServeMux()
	mux.HandleFunc("POST /payments", h.CreatePayment)
	mux.HandleFunc("GET /payments/{payment_id}", h.GetPayment)

	body := `{"order_id":"6524cf89-9278-42ff-8311-c6ef2be48705","amount_kopecks":50000,"currency":"RUB","bank_account_id":"acct-demo"}`
	req := httptest.NewRequest(http.MethodPost, "/payments", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "order-1-pay")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create status=%d body=%s", rec.Code, rec.Body.String())
	}
	var created paymentResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.State != string(domain.StatePending) || created.AmountKopecks != 50_000 {
		t.Fatalf("created=%+v", created)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/payments/"+created.ID, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("get status=%d", rec.Code)
	}
}

type recordingRepo struct {
	byKey   map[string]domain.Payment
	byOrder map[uuid.UUID]domain.Payment
	byID    map[uuid.UUID]domain.Payment
}

func (r *recordingRepo) Insert(_ context.Context, payment domain.Payment) error {
	if r.byID == nil {
		r.byID = map[uuid.UUID]domain.Payment{}
	}
	if _, ok := r.byKey[payment.IdempotencyKey]; ok {
		return application.ErrUniqueViolation
	}
	if _, ok := r.byOrder[payment.OrderID]; ok {
		return application.ErrUniqueViolation
	}
	r.byKey[payment.IdempotencyKey] = payment
	r.byOrder[payment.OrderID] = payment
	r.byID[payment.ID] = payment
	return nil
}

func (r *recordingRepo) GetByID(_ context.Context, id uuid.UUID) (domain.Payment, error) {
	p, ok := r.byID[id]
	if !ok {
		return domain.Payment{}, domain.ErrNotFound
	}
	return p, nil
}

func (r *recordingRepo) GetByIdempotencyKey(_ context.Context, key string) (domain.Payment, error) {
	p, ok := r.byKey[key]
	if !ok {
		return domain.Payment{}, domain.ErrNotFound
	}
	return p, nil
}

func (r *recordingRepo) UpdateState(_ context.Context, id uuid.UUID, state domain.State, lastStep *string) (domain.Payment, error) {
	p, ok := r.byID[id]
	if !ok {
		return domain.Payment{}, domain.ErrNotFound
	}
	p.State = state
	if lastStep != nil {
		p.LastConfirmedStep = lastStep
	}
	r.byID[id] = p
	r.byKey[p.IdempotencyKey] = p
	r.byOrder[p.OrderID] = p
	return p, nil
}
