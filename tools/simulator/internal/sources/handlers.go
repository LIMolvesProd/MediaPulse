package sources

import (
	"encoding/json"
	"net/http"
	"strconv"

	"mediapulse/tools/simulator/internal/scenarios"
)

type Handlers struct {
	store   *Store
	scenes  *scenarios.Registry
	trigger func() error
}

func NewHandlers(store *Store, scenes *scenarios.Registry, trigger func() error) *Handlers {
	return &Handlers{store: store, scenes: scenes, trigger: trigger}
}

func (h *Handlers) Health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *Handlers) Ready(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
}

func (h *Handlers) ListPaged(w http.ResponseWriter, r *http.Request) {
	if h.applyScenario(w, r) {
		return
	}
	page := 1
	if raw := r.URL.Query().Get("page"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 {
			writeErr(w, http.StatusBadRequest, "invalid_request", "The request does not match the contract.")
			return
		}
		page = n
	}
	limit := 20
	if raw := r.URL.Query().Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 100 {
			writeErr(w, http.StatusBadRequest, "invalid_request", "The request does not match the contract.")
			return
		}
		limit = n
	}
	resp, err := h.store.Page(page, limit)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid_request", "The request does not match the contract.")
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (h *Handlers) ListCursor(w http.ResponseWriter, r *http.Request) {
	if h.applyScenario(w, r) {
		return
	}
	cursor := r.URL.Query().Get("cursor")
	limit := 20
	if raw := r.URL.Query().Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 100 {
			writeErr(w, http.StatusBadRequest, "invalid_request", "The request does not match the contract.")
			return
		}
		limit = n
	}
	resp, err := h.store.Cursor(cursor, limit)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid_request", "The request does not match the contract.")
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (h *Handlers) TriggerWebhook(w http.ResponseWriter, r *http.Request) {
	if h.trigger == nil {
		writeErr(w, http.StatusServiceUnavailable, "temporarily_unavailable", "Webhook target is not configured.")
		return
	}
	if err := h.trigger(); err != nil {
		writeErr(w, http.StatusBadGateway, "delivery_failed", err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handlers) SetScenario(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Name == "" {
		writeErr(w, http.StatusBadRequest, "invalid_request", "The request does not match the contract.")
		return
	}
	if err := h.scenes.SetActive(body.Name); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	name, spec := h.scenes.Active()
	writeJSON(w, http.StatusOK, map[string]any{"active": name, "spec": spec})
}

func (h *Handlers) GetScenario(w http.ResponseWriter, r *http.Request) {
	name, spec := h.scenes.Active()
	writeJSON(w, http.StatusOK, map[string]any{"active": name, "spec": spec})
}

func (h *Handlers) applyScenario(w http.ResponseWriter, r *http.Request) bool {
	override := r.Header.Get("X-Simulator-Scenario")
	if override == "" {
		override = r.URL.Query().Get("scenario")
	}
	spec := h.scenes.Resolve(override)
	blocked, status, code, message := scenarios.Apply(spec)
	if !blocked {
		return false
	}
	writeErr(w, status, code, message)
	return true
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func writeErr(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, APIError{Code: code, Message: message})
}
