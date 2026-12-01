package bank

import "errors"

var (
	ErrNotFound            = errors.New("not found")
	ErrInvalidRequest      = errors.New("invalid request")
	ErrIdempotencyConflict = errors.New("idempotency conflict")
	ErrConflict            = errors.New("conflict")
	ErrUnavailable         = errors.New("unavailable")
)
