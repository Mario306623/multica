-- Refuse the rollback rather than silently destroy stage scoping that has been
-- configured, matching 584's stance on this same table.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM quick_action WHERE cardinality(status_keys) > 0) THEN
        RAISE EXCEPTION 'cannot roll back 763: quick actions scoped to statuses still exist'
            USING HINT = 'Clear status_keys on every quick action before retrying; this migration will not delete user data.';
    END IF;
END
$$;

ALTER TABLE quick_action
    DROP COLUMN IF EXISTS status_keys;
