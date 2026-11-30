ALTER TABLE payments.payments
    ADD COLUMN IF NOT EXISTS last_confirmed_step TEXT
        CHECK (last_confirmed_step IS NULL OR last_confirmed_step IN ('authorize', 'reserve', 'capture', 'activate'));

CREATE TABLE IF NOT EXISTS payments.saga_steps (
    payment_id       UUID NOT NULL REFERENCES payments.payments (id) ON DELETE CASCADE,
    step             TEXT NOT NULL CHECK (step IN ('authorize', 'reserve', 'capture', 'activate')),
    status           TEXT NOT NULL CHECK (status IN ('succeeded', 'declined', 'failed', 'unknown')),
    idempotency_key  TEXT NOT NULL,
    external_ref     TEXT,
    detail           TEXT,
    confirmed_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (payment_id, step),
    UNIQUE (idempotency_key)
);

CREATE INDEX IF NOT EXISTS saga_steps_payment_confirmed_idx
    ON payments.saga_steps (payment_id, confirmed_at);
