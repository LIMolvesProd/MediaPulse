DROP TABLE IF EXISTS payments.saga_steps;
ALTER TABLE payments.payments DROP COLUMN IF EXISTS last_confirmed_step;
