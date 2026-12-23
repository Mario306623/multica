-- Personal space: every member gets one private, self-only project per
-- workspace that holds issues filed without a chosen project, so "no project"
-- stops being a reachable state in the clients. personal_owner_id is null for
-- ordinary projects and the owning user's id for a personal space. No foreign
-- key (repo rule); membership removal and workspace teardown clean these rows
-- in application code.
ALTER TABLE project ADD COLUMN IF NOT EXISTS personal_owner_id UUID;

-- Backfill a personal space for every existing member: private visibility, the
-- owner as lead and creator, with a neutral title that current clients render
-- from i18n rather than the stored text.
INSERT INTO project (
    workspace_id, title, status, visibility,
    personal_owner_id, creator_type, creator_id, lead_type, lead_id
)
SELECT m.workspace_id, '我的空间', 'in_progress', 'private',
       m.user_id, 'member', m.user_id, 'member', m.user_id
FROM member m
WHERE NOT EXISTS (
    SELECT 1 FROM project p
    WHERE p.workspace_id = m.workspace_id AND p.personal_owner_id = m.user_id
);

-- The owner is the only project_member row, which is what keeps the private
-- space visible to them and hidden from everyone else.
INSERT INTO project_member (workspace_id, project_id, user_id, added_by)
SELECT p.workspace_id, p.id, p.personal_owner_id, p.personal_owner_id
FROM project p
WHERE p.personal_owner_id IS NOT NULL
ON CONFLICT (project_id, user_id) DO NOTHING;

-- Move existing project-less issues into their creator's personal space. Only
-- member-created issues whose creator still owns a personal space in the same
-- workspace are reassigned; agent-created ones stay unassigned.
UPDATE issue i
SET project_id = p.id, updated_at = now()
FROM project p
WHERE i.project_id IS NULL
  AND i.creator_type = 'member'
  AND p.workspace_id = i.workspace_id
  AND p.personal_owner_id = i.creator_id;
