-- Password sign-in. NULL means the account has no password yet: accounts
-- created before this column existed, and accounts that only ever sign in with
-- Google. Those users set one through the password-reset flow.
ALTER TABLE "user"
    ADD COLUMN IF NOT EXISTS password_hash TEXT;
