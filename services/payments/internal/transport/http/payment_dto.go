package http

import (
	"time"

	"mediapulse/services/payments/internal/payment/domain"
)

type createPaymentRequest struct {
	OrderID       string `json:"order_id"`
	AmountKopecks int64  `json:"amount_kopecks"`
	Currency      string `json:"currency"`
	BankAccountID string `json:"bank_account_id"`
}

type paymentResponse struct {
	ID                string  `json:"id"`
	OrderID           string  `json:"order_id"`
	AmountKopecks     int64   `json:"amount_kopecks"`
	Currency          string  `json:"currency"`
	State             string  `json:"state"`
	BankAccountID     string  `json:"bank_account_id"`
	LastConfirmedStep *string `json:"last_confirmed_step"`
	CreatedAt         string  `json:"created_at"`
	UpdatedAt         string  `json:"updated_at"`
}

func toPaymentResponse(p domain.Payment) paymentResponse {
	return paymentResponse{
		ID:                p.ID.String(),
		OrderID:           p.OrderID.String(),
		AmountKopecks:     p.AmountKopecks,
		Currency:          p.Currency,
		State:             string(p.State),
		BankAccountID:     p.BankAccountID,
		LastConfirmedStep: p.LastConfirmedStep,
		CreatedAt:         p.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:         p.UpdatedAt.UTC().Format(time.RFC3339),
	}
}
