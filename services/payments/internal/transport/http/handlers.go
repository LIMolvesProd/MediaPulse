package http

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/google/uuid"

	"mediapulse/services/payments/internal/payment/application"
	"mediapulse/services/payments/internal/payment/domain"
)

type PingDB func(ctx context.Context) error

type Handlers struct {
	ping     PingDB
	payments *application.Service
}

func NewHandlers(ping PingDB, payments *application.Service) *Handlers {
	return &Handlers{ping: ping, payments: payments}
}

func (h *Handlers) Health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *Handlers) Ready(w http.ResponseWriter, r *http.Request) {
	if h.ping == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{
			"status": "not_ready",
			"reason": "database not configured",
		})
		return
	}

	if err := h.ping(r.Context()); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{
			"status": "not_ready",
			"reason": "database unavailable",
		})
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
}

func (h *Handlers) CreatePayment(w http.ResponseWriter, r *http.Request) {
	if h.payments == nil {
		writeAPIError(w, http.StatusServiceUnavailable, "unavailable", "Payments are not configured.")
		return
	}
	key := r.Header.Get("Idempotency-Key")
	var body createPaymentRequest
	if err := decodeJSON(r, &body); err != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid_request", "The request does not match the contract.")
		return
	}
	orderID, err := uuid.Parse(body.OrderID)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid_request", "The request does not match the contract.")
		return
	}
	result, err := h.payments.Create(r.Context(), domain.CreateCommand{
		IdempotencyKey: key,
		OrderID:        orderID,
		AmountKopecks:  body.AmountKopecks,
		Currency:       body.Currency,
		BankAccountID:  body.BankAccountID,
	})
	if err != nil {
		writePaymentErr(w, err)
		return
	}
	status := http.StatusOK
	if result.Created {
		status = http.StatusCreated
	}
	writeJSON(w, status, toPaymentResponse(result.Payment))
}

func (h *Handlers) GetPayment(w http.ResponseWriter, r *http.Request) {
	if h.payments == nil {
		writeAPIError(w, http.StatusServiceUnavailable, "unavailable", "Payments are not configured.")
		return
	}
	id, err := uuid.Parse(r.PathValue("payment_id"))
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid_request", "The request does not match the contract.")
		return
	}
	payment, err := h.payments.Get(r.Context(), id)
	if err != nil {
		writePaymentErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toPaymentResponse(payment))
}

func (h *Handlers) BankWebhook(w http.ResponseWriter, r *http.Request) {
	if h.payments == nil {
		writeAPIError(w, http.StatusServiceUnavailable, "unavailable", "Payments are not configured.")
		return
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid_request", "The request does not match the contract.")
		return
	}
	result, err := h.payments.HandleBankWebhook(r.Context(), r.Header.Get("X-Bank-Signature"), raw)
	if err != nil {
		switch {
		case errors.Is(err, application.ErrWebhookNotConfigured):
			writeAPIError(w, http.StatusServiceUnavailable, "unavailable", "Bank webhook handling is not configured.")
		case errors.Is(err, application.ErrInvalidSignature):
			writeAPIError(w, http.StatusUnauthorized, "invalid_signature", "Bank webhook signature is invalid.")
		case errors.Is(err, domain.ErrInvalidRequest):
			writeAPIError(w, http.StatusBadRequest, "invalid_request", "The request does not match the contract.")
		default:
			writeAPIError(w, http.StatusInternalServerError, "internal_error", "Unexpected payments error.")
		}
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{
		"accepted":  result.Accepted,
		"duplicate": result.Duplicate,
	})
}

func (h *Handlers) ExecutePayment(w http.ResponseWriter, r *http.Request) {
	if h.payments == nil {
		writeAPIError(w, http.StatusServiceUnavailable, "unavailable", "Payments are not configured.")
		return
	}
	id, err := uuid.Parse(r.PathValue("payment_id"))
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid_request", "The request does not match the contract.")
		return
	}
	payment, err := h.payments.Execute(r.Context(), id)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			writePaymentErr(w, err)
			return
		}
		// Saga may stop after saving progress; return current payment when available.
		if latest, getErr := h.payments.Get(r.Context(), id); getErr == nil {
			writeJSON(w, http.StatusOK, toPaymentResponse(latest))
			return
		}
		writeAPIError(w, http.StatusConflict, "saga_stopped", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, toPaymentResponse(payment))
}

func decodeJSON(r *http.Request, dest any) error {
	dec := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	dec.DisallowUnknownFields()
	return dec.Decode(dest)
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

type apiError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func writeAPIError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, apiError{Code: code, Message: message})
}

func writePaymentErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, domain.ErrNotFound):
		writeAPIError(w, http.StatusNotFound, "not_found", "The requested payment was not found.")
	case errors.Is(err, domain.ErrIdempotencyConflict):
		writeAPIError(w, http.StatusConflict, "idempotency_conflict", "Idempotency-Key was reused with a different request.")
	case errors.Is(err, domain.ErrOrderPaymentExists):
		writeAPIError(w, http.StatusConflict, "order_payment_exists", "This order already has a payment.")
	case errors.Is(err, domain.ErrInvalidRequest):
		writeAPIError(w, http.StatusBadRequest, "invalid_request", "The request does not match the contract.")
	default:
		writeAPIError(w, http.StatusInternalServerError, "internal_error", "Unexpected payments error.")
	}
}
