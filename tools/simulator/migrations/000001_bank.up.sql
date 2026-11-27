CREATE TABLE IF NOT EXISTS bank_accounts (
    account_id         TEXT PRIMARY KEY,
    currency           TEXT NOT NULL CHECK (currency = 'RUB'),
    available_kopecks  BIGINT NOT NULL CHECK (available_kopecks >= 0),
    held_kopecks       BIGINT NOT NULL CHECK (held_kopecks >= 0)
);

CREATE TABLE IF NOT EXISTS bank_operations (
    operation_id         UUID PRIMARY KEY,
    account_id           TEXT NOT NULL REFERENCES bank_accounts (account_id),
    type                 TEXT NOT NULL CHECK (type IN ('authorize', 'capture', 'void', 'refund')),
    status               TEXT NOT NULL CHECK (status IN ('succeeded', 'declined')),
    amount_kopecks       BIGINT NOT NULL CHECK (amount_kopecks >= 1),
    currency             TEXT NOT NULL CHECK (currency = 'RUB'),
    parent_operation_id  UUID NULL REFERENCES bank_operations (operation_id),
    idempotency_key      TEXT NOT NULL,
    request_hash         TEXT NOT NULL,
    created_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (idempotency_key)
);

CREATE INDEX IF NOT EXISTS bank_operations_account_created_idx
    ON bank_operations (account_id, created_at DESC);
