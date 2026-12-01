package saga

import (
	"time"

	"github.com/google/uuid"
)

type StepName string

const (
	StepAuthorize StepName = "authorize"
	StepReserve   StepName = "reserve"
	StepCapture   StepName = "capture"
	StepActivate  StepName = "activate"
	StepVoid      StepName = "void"
	StepCancel    StepName = "cancel"
	StepRefund    StepName = "refund"
)

var HappyPath = []StepName{StepAuthorize, StepReserve, StepCapture, StepActivate}

type StepStatus string

const (
	StatusSucceeded StepStatus = "succeeded"
	StatusDeclined  StepStatus = "declined"
	StatusFailed    StepStatus = "failed"
	StatusUnknown   StepStatus = "unknown"
)

type Step struct {
	PaymentID      uuid.UUID
	Step           StepName
	Status         StepStatus
	IdempotencyKey string
	ExternalRef    string
	Detail         string
	ConfirmedAt    time.Time
}

func StepKey(paymentID uuid.UUID, step StepName) string {
	return paymentID.String() + "-" + string(step)
}
