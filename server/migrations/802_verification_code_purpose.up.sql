-- What a verification code may be redeemed for. A code issued for one flow must
-- not verify in the other, so both the issue and the consume queries filter on
-- it. The default marks rows written before this column existed as 'legacy',
-- which no flow accepts: a sign-in code outstanding during the upgrade cannot
-- be replayed as a signup or password-reset code.
ALTER TABLE verification_code
    ADD COLUMN IF NOT EXISTS purpose TEXT NOT NULL DEFAULT 'legacy';

-- A database that already carries the column from an earlier purpose-scoped
-- scheme keeps that scheme's CHECK, which rejects the purposes introduced
-- here. No flow writes a purpose the server does not mint itself.
ALTER TABLE verification_code
    DROP CONSTRAINT IF EXISTS verification_code_purpose_check;
