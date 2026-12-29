-- Per-email consecutive password failures. Without it, guessing is bounded only
-- by the per-IP rate limiter, which a distributed client does not share. The
-- unique index on email is built concurrently in 804.
CREATE TABLE IF NOT EXISTS password_login_lockout (
    email TEXT NOT NULL,
    consecutive_failures INTEGER NOT NULL DEFAULT 0 CHECK (consecutive_failures >= 0),
    locked_until TIMESTAMPTZ,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
