CREATE TABLE IF NOT EXISTS payments.outbox (
    id              UUID PRIMARY KEY,
    aggregate_id    UUID NOT NULL,
    event_type      TEXT NOT NULL,
    event_version   INT NOT NULL CHECK (event_version >= 1),
    payload         JSONB NOT NULL,
    correlation_id  TEXT NOT NULL,
    occurred_at     TIMESTAMPTZ NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    published_at    TIMESTAMPTZ,
    locked_until    TIMESTAMPTZ,
    locked_by       TEXT,
    attempts        INT NOT NULL DEFAULT 0 CHECK (attempts >= 0)
);

CREATE INDEX IF NOT EXISTS outbox_unpublished_idx
    ON payments.outbox (created_at ASC)
    WHERE published_at IS NULL;

ALTER TABLE payments.payments
    ADD COLUMN IF NOT EXISTS saga_attempts INT NOT NULL DEFAULT 0 CHECK (saga_attempts >= 0),
    ADD COLUMN IF NOT EXISTS saga_next_attempt_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS saga_locked_until TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS saga_locked_by TEXT;

ALTER TABLE payments.payments
    DROP CONSTRAINT IF EXISTS payments_payments_last_confirmed_step_check;

ALTER TABLE payments.payments
    ADD CONSTRAINT payments_payments_last_confirmed_step_check
        CHECK (
            last_confirmed_step IS NULL
            OR last_confirmed_step IN ('authorize', 'reserve', 'capture', 'activate', 'void', 'cancel', 'refund')
        );

ALTER TABLE payments.saga_steps
    DROP CONSTRAINT IF EXISTS saga_steps_step_check;

ALTER TABLE payments.saga_steps
    ADD CONSTRAINT saga_steps_step_check
        CHECK (step IN ('authorize', 'reserve', 'capture', 'activate', 'void', 'cancel', 'refund'));

CREATE INDEX IF NOT EXISTS payments_saga_recovery_idx
    ON payments.payments (saga_next_attempt_at NULLS FIRST, updated_at)
    WHERE last_confirmed_step IS DISTINCT FROM 'activate'
      AND state IN ('pending', 'held', 'captured');
