CREATE TABLE IF NOT EXISTS payments.payments (
    id               UUID PRIMARY KEY,
    order_id         UUID NOT NULL,
    amount_kopecks   BIGINT NOT NULL CHECK (amount_kopecks >= 1),
    currency         TEXT NOT NULL CHECK (currency = 'RUB'),
    state            TEXT NOT NULL CHECK (state IN ('pending', 'held', 'captured', 'declined', 'voided', 'refunded')),
    bank_account_id  TEXT NOT NULL CHECK (char_length(bank_account_id) BETWEEN 1 AND 128),
    idempotency_key  TEXT NOT NULL CHECK (char_length(idempotency_key) BETWEEN 1 AND 128),
    request_hash     TEXT NOT NULL,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT payments_order_id_unique UNIQUE (order_id),
    CONSTRAINT payments_idempotency_key_unique UNIQUE (idempotency_key)
);

CREATE INDEX IF NOT EXISTS payments_state_idx ON payments.payments (state);
