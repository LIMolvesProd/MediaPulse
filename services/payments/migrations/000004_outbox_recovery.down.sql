DROP INDEX IF EXISTS payments.payments_saga_recovery_idx;

ALTER TABLE payments.payments
    DROP CONSTRAINT IF EXISTS payments_payments_last_confirmed_step_check;

ALTER TABLE payments.payments
    ADD CONSTRAINT payments_payments_last_confirmed_step_check
        CHECK (
            last_confirmed_step IS NULL
            OR last_confirmed_step IN ('authorize', 'reserve', 'capture', 'activate')
        );

ALTER TABLE payments.saga_steps
    DROP CONSTRAINT IF EXISTS saga_steps_step_check;

ALTER TABLE payments.saga_steps
    ADD CONSTRAINT saga_steps_step_check
        CHECK (step IN ('authorize', 'reserve', 'capture', 'activate'));

ALTER TABLE payments.payments
    DROP COLUMN IF EXISTS saga_attempts,
    DROP COLUMN IF EXISTS saga_next_attempt_at,
    DROP COLUMN IF EXISTS saga_locked_until,
    DROP COLUMN IF EXISTS saga_locked_by;

DROP TABLE IF EXISTS payments.outbox;
