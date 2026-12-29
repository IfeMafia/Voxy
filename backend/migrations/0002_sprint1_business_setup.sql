-- Voxy Sprint 1 (IFE-61/62/66/69): auth token revocation, email
-- verification, OTP lookup index, and inventory reservation integrity.
-- Apply after 0001_baseline.sql. WARNING: do not run against the live Neon
-- database until the shadow-named database is confirmed and backed up.

ALTER TABLE users ADD COLUMN IF NOT EXISTS token_version INTEGER NOT NULL DEFAULT 0;
ALTER TABLE users ADD COLUMN IF NOT EXISTS email_verified_at TIMESTAMPTZ;

CREATE INDEX IF NOT EXISTS otp_tokens_email_purpose_idx
  ON otp_tokens(email, purpose, created_at DESC);

ALTER TABLE inventory_reservations
  ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ NOT NULL DEFAULT now();

CREATE INDEX IF NOT EXISTS inventory_reservations_business_status_idx
  ON inventory_reservations(business_id, status, expires_at);

DO $$
BEGIN
  IF NOT EXISTS (
    SELECT 1 FROM pg_constraint WHERE conname = 'inventory_reservations_status_check'
  ) THEN
    ALTER TABLE inventory_reservations
      ADD CONSTRAINT inventory_reservations_status_check
      CHECK (status IN ('held', 'released', 'committed'));
  END IF;
  IF NOT EXISTS (
    SELECT 1 FROM pg_constraint WHERE conname = 'products_stock_non_negative'
  ) THEN
    ALTER TABLE products
      ADD CONSTRAINT products_stock_non_negative
      CHECK (stock_quantity IS NULL OR stock_quantity >= 0);
  END IF;
END $$;
