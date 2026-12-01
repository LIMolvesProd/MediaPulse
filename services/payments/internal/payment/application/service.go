package application

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"mediapulse/services/payments/internal/payment/domain"
	"mediapulse/services/payments/internal/payment/saga"
)

type PurchaseRunner interface {
	Enabled() bool
	Run(ctx context.Context, paymentID uuid.UUID) (domain.Payment, error)
}

type Service struct {
	repo          Repository
	cache         IdempotencyCache
	purchase      PurchaseRunner
	webhookSecret string
	webhookInbox  BankWebhookInbox
	webhookSteps  saga.StepStore
	log           *slog.Logger
	now           func() time.Time
	newID         func() uuid.UUID
}

func NewService(repo Repository, cache IdempotencyCache, log *slog.Logger) *Service {
	if log == nil {
		log = slog.Default()
	}
	return &Service{
		repo:  repo,
		cache: cache,
		log:   log,
		now:   func() time.Time { return time.Now().UTC() },
		newID: uuid.New,
	}
}

func (s *Service) SetPurchaseRunner(runner PurchaseRunner) {
	s.purchase = runner
}

type CreateResult struct {
	Payment domain.Payment
	Created bool
}

func (s *Service) Create(ctx context.Context, cmd domain.CreateCommand) (CreateResult, error) {
	if err := cmd.Validate(); err != nil {
		return CreateResult{}, err
	}
	hash := requestHash(cmd)

	if s.cache != nil {
		if cached, ok, err := s.cache.Get(ctx, cmd.IdempotencyKey); err == nil && ok {
			if cached.RequestHash != hash {
				return CreateResult{}, domain.ErrIdempotencyConflict
			}
			cached = s.maybePurchase(ctx, cached)
			return CreateResult{Payment: cached, Created: false}, nil
		}
	}

	if existing, err := s.repo.GetByIdempotencyKey(ctx, cmd.IdempotencyKey); err == nil {
		if existing.RequestHash != hash {
			return CreateResult{}, domain.ErrIdempotencyConflict
		}
		existing = s.maybePurchase(ctx, existing)
		s.cacheSet(ctx, existing)
		return CreateResult{Payment: existing, Created: false}, nil
	} else if !errors.Is(err, domain.ErrNotFound) {
		return CreateResult{}, err
	}

	now := s.now()
	payment := domain.Payment{
		ID:             s.newID(),
		OrderID:        cmd.OrderID,
		AmountKopecks:  cmd.AmountKopecks,
		Currency:       cmd.Currency,
		State:          domain.StatePending,
		BankAccountID:  cmd.BankAccountID,
		IdempotencyKey: cmd.IdempotencyKey,
		RequestHash:    hash,
		CreatedAt:      now,
		UpdatedAt:      now,
	}

	if err := s.repo.Insert(ctx, payment); err != nil {
		if isUniqueViolation(err) {
			// Concurrent insert: resolve via idempotency key or order uniqueness.
			if existing, getErr := s.repo.GetByIdempotencyKey(ctx, cmd.IdempotencyKey); getErr == nil {
				if existing.RequestHash != hash {
					return CreateResult{}, domain.ErrIdempotencyConflict
				}
				existing = s.maybePurchase(ctx, existing)
				s.cacheSet(ctx, existing)
				return CreateResult{Payment: existing, Created: false}, nil
			}
			return CreateResult{}, domain.ErrOrderPaymentExists
		}
		return CreateResult{}, err
	}

	s.cacheSet(ctx, payment)
	payment = s.maybePurchase(ctx, payment)
	return CreateResult{Payment: payment, Created: true}, nil
}

func (s *Service) Get(ctx context.Context, id uuid.UUID) (domain.Payment, error) {
	if id == uuid.Nil {
		return domain.Payment{}, domain.ErrInvalidRequest
	}
	return s.repo.GetByID(ctx, id)
}

// Execute continues the purchase saga for an existing payment.
func (s *Service) Execute(ctx context.Context, id uuid.UUID) (domain.Payment, error) {
	if id == uuid.Nil {
		return domain.Payment{}, domain.ErrInvalidRequest
	}
	if s.purchase == nil || !s.purchase.Enabled() {
		return domain.Payment{}, fmt.Errorf("purchase saga is not configured")
	}
	if _, err := s.repo.GetByID(ctx, id); err != nil {
		return domain.Payment{}, err
	}
	return s.purchase.Run(ctx, id)
}

func (s *Service) maybePurchase(ctx context.Context, payment domain.Payment) domain.Payment {
	if s.purchase == nil || !s.purchase.Enabled() {
		return payment
	}
	updated, err := s.purchase.Run(ctx, payment.ID)
	if err != nil {
		s.log.Warn("purchase saga stopped or failed", "payment_id", payment.ID, "error", err)
	}
	if updated.ID != uuid.Nil {
		s.cacheSet(ctx, updated)
		return updated
	}
	if latest, getErr := s.repo.GetByID(ctx, payment.ID); getErr == nil {
		s.cacheSet(ctx, latest)
		return latest
	}
	return payment
}

func (s *Service) cacheSet(ctx context.Context, payment domain.Payment) {
	if s.cache == nil {
		return
	}
	if err := s.cache.Set(ctx, payment); err != nil {
		s.log.Warn("idempotency cache set failed", "error", err, "key", payment.IdempotencyKey)
	}
}

func requestHash(cmd domain.CreateCommand) string {
	raw := fmt.Sprintf("%s|%d|%s|%s", cmd.OrderID.String(), cmd.AmountKopecks, cmd.Currency, cmd.BankAccountID)
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// ErrUniqueViolation is returned by repositories when a unique constraint fails.
var ErrUniqueViolation = errors.New("unique violation")

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return true
	}
	return errors.Is(err, ErrUniqueViolation)
}
