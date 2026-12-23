-- Roll the personal space change back: detach issues filed into a personal
-- space, drop the owner membership rows and the projects themselves, then the
-- column. No foreign keys mean the cleanup is explicit here.
UPDATE issue
SET project_id = NULL
WHERE project_id IN (SELECT id FROM project WHERE personal_owner_id IS NOT NULL);

DELETE FROM project_member
WHERE project_id IN (SELECT id FROM project WHERE personal_owner_id IS NOT NULL);

DELETE FROM project
WHERE personal_owner_id IS NOT NULL;

ALTER TABLE project DROP COLUMN IF EXISTS personal_owner_id;
