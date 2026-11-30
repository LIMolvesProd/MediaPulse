package saga

import (
	"context"

	"github.com/google/uuid"

	"mediapulse/services/payments/internal/payment/domain"
)

// PurchaseAdapter exposes Runner to the application layer without saga step details.
type PurchaseAdapter struct {
	Runner *Runner
}

func (a PurchaseAdapter) Enabled() bool {
	return a.Runner != nil && a.Runner.Enabled()
}

func (a PurchaseAdapter) Run(ctx context.Context, paymentID uuid.UUID) (domain.Payment, error) {
	payment, _, err := a.Runner.Run(ctx, paymentID)
	return payment, err
}
