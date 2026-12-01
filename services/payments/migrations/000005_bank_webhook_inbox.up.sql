CREATE TABLE IF NOT EXISTS payments.bank_webhook_inbox (
    notification_id UUID PRIMARY KEY,
    operation_id    UUID NOT NULL,
    operation_type  TEXT NOT NULL CHECK (operation_type IN ('authorize', 'capture', 'void', 'refund')),
    operation_status TEXT NOT NULL CHECK (operation_status IN ('succeeded', 'declined')),
    payload         JSONB NOT NULL,
    received_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    processed_at    TIMESTAMPTZ,
    duplicate_count INT NOT NULL DEFAULT 0 CHECK (duplicate_count >= 0)
);

CREATE INDEX IF NOT EXISTS bank_webhook_inbox_operation_idx
    ON payments.bank_webhook_inbox (operation_id, received_at DESC);
