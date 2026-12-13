package bank

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/google/uuid"
)

type Handlers struct {
	svc *Service
}

func NewHandlers(svc *Service) *Handlers {
	return &Handlers{svc: svc}
}

func (h *Handlers) GetAccount(w http.ResponseWriter, r *http.Request) {
	acc, err := h.svc.GetAccount(r.Context(), r.PathValue("account_id"))
	if err != nil {
		writeBankErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, acc)
}

func (h *Handlers) ListOperations(w http.ResponseWriter, r *http.Request) {
	limit := 50
	if raw := r.URL.Query().Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil {
			writeBankErr(w, ErrInvalidRequest)
			return
		}
		limit = n
	}
	items, err := h.svc.ListOperations(r.Context(), r.PathValue("account_id"), limit)
	if err != nil {
		writeBankErr(w, err)
		return
	}
	dtos := make([]OperationDTO, 0, len(items))
	for _, item := range items {
		dtos = append(dtos, item.ToDTO())
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": dtos})
}

func (h *Handlers) GetByIdempotencyKey(w http.ResponseWriter, r *http.Request) {
	key := r.URL.Query().Get("idempotency_key")
	if key == "" || len(key) > 128 {
		writeBankErr(w, ErrInvalidRequest)
		return
	}
	op, err := h.svc.GetByIdempotencyKey(r.Context(), key)
	if err != nil {
		writeBankErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, op.ToDTO())
}

func (h *Handlers) GetOperation(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("operation_id"))
	if err != nil {
		writeBankErr(w, ErrInvalidRequest)
		return
	}
	op, err := h.svc.GetOperation(r.Context(), id)
	if err != nil {
		writeBankErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, op.ToDTO())
}

func (h *Handlers) Authorize(w http.ResponseWriter, r *http.Request) {
	key, ok := idempotencyKey(r)
	if !ok {
		writeBankErr(w, ErrInvalidRequest)
		return
	}
	var req AuthorizeRequest
	if err := decodeJSON(r, &req); err != nil {
		writeBankErr(w, ErrInvalidRequest)
		return
	}
	op, err := h.svc.Authorize(r.Context(), key, req)
	if err != nil {
		writeBankErr(w, err)
		return
	}
	if dropResponse(r) {
		// Operation is committed; client sees a transport/business failure.
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, op.ToDTO())
}

func (h *Handlers) Capture(w http.ResponseWriter, r *http.Request) {
	key, ok := idempotencyKey(r)
	if !ok {
		writeBankErr(w, ErrInvalidRequest)
		return
	}
	var body struct {
		AuthorizeOperationID string `json:"authorize_operation_id"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeBankErr(w, ErrInvalidRequest)
		return
	}
	id, err := uuid.Parse(body.AuthorizeOperationID)
	if err != nil {
		writeBankErr(w, ErrInvalidRequest)
		return
	}
	op, err := h.svc.Capture(r.Context(), key, CaptureRequest{AuthorizeOperationID: id})
	if err != nil {
		writeBankErr(w, err)
		return
	}
	if dropResponse(r) {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, op.ToDTO())
}

func (h *Handlers) Void(w http.ResponseWriter, r *http.Request) {
	key, ok := idempotencyKey(r)
	if !ok {
		writeBankErr(w, ErrInvalidRequest)
		return
	}
	var body struct {
		AuthorizeOperationID string `json:"authorize_operation_id"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeBankErr(w, ErrInvalidRequest)
		return
	}
	id, err := uuid.Parse(body.AuthorizeOperationID)
	if err != nil {
		writeBankErr(w, ErrInvalidRequest)
		return
	}
	op, err := h.svc.Void(r.Context(), key, VoidRequest{AuthorizeOperationID: id})
	if err != nil {
		writeBankErr(w, err)
		return
	}
	if dropResponse(r) {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, op.ToDTO())
}

func (h *Handlers) NotifyOperation(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("operation_id"))
	if err != nil {
		writeBankErr(w, ErrInvalidRequest)
		return
	}
	op, err := h.svc.DeliverWebhook(r.Context(), id)
	if err != nil {
		writeBankErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"delivered":       true,
		"notification_id": op.OperationID.String(),
	})
}

func (h *Handlers) Refund(w http.ResponseWriter, r *http.Request) {
	key, ok := idempotencyKey(r)
	if !ok {
		writeBankErr(w, ErrInvalidRequest)
		return
	}
	var body struct {
		CaptureOperationID string `json:"capture_operation_id"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeBankErr(w, ErrInvalidRequest)
		return
	}
	id, err := uuid.Parse(body.CaptureOperationID)
	if err != nil {
		writeBankErr(w, ErrInvalidRequest)
		return
	}
	op, err := h.svc.Refund(r.Context(), key, RefundRequest{CaptureOperationID: id})
	if err != nil {
		writeBankErr(w, err)
		return
	}
	if dropResponse(r) {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, op.ToDTO())
}

func idempotencyKey(r *http.Request) (string, bool) {
	key := r.Header.Get("Idempotency-Key")
	if key == "" || len(key) > 128 {
		return "", false
	}
	return key, true
}

func dropResponse(r *http.Request) bool {
	return r.Header.Get("X-Bank-Fault") == "drop_response"
}

func decodeJSON(r *http.Request, dest any) error {
	dec := json.NewDecoder(r.Body)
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

func writeBankErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		writeJSON(w, http.StatusNotFound, apiError{Code: "not_found", Message: "The requested resource was not found."})
	case errors.Is(err, ErrIdempotencyConflict):
		writeJSON(w, http.StatusConflict, apiError{Code: "idempotency_conflict", Message: "Idempotency-Key was reused with a different request."})
	case errors.Is(err, ErrInvalidRequest):
		writeJSON(w, http.StatusBadRequest, apiError{Code: "invalid_request", Message: "The request does not match the contract."})
	case errors.Is(err, ErrUnavailable):
		writeJSON(w, http.StatusServiceUnavailable, apiError{Code: "unavailable", Message: "Payments bank webhook URL is not configured."})
	default:
		writeJSON(w, http.StatusInternalServerError, apiError{Code: "internal_error", Message: "Unexpected bank error."})
	}
}
