-- Quick actions gain an optional set of issue statuses they apply to.
--
-- A quick action is workspace furniture: the same shortlist showed up on every
-- issue, whichever stage it was at. For stage-bound presets ("confirm the
-- customer accepted this", "the deploy is verified") that is a wrong affordance
-- on 5 of 6 boards — the click is accepted, an agent is dispatched, and the
-- human only learns the stage was wrong from what comes back.
--
-- Empty array = applies to every status, which is every row written before this
-- migration, so existing workspaces keep their current sidebar.
--
-- Status KEYS are stored rather than status ids: `issue.status` holds the key
-- (see IssueStatusEntry.key), keys are immutable after creation, and agent
-- instructions reference keys too. A key that no longer exists simply never
-- matches, so a deleted custom status degrades to "hidden" rather than to a
-- button that fires on every issue.
--
-- No index: the catalog is read per workspace and filtered in memory, and the
-- run path looks the row up by id.
ALTER TABLE quick_action
    ADD COLUMN IF NOT EXISTS status_keys TEXT[] NOT NULL DEFAULT '{}';

COMMENT ON COLUMN quick_action.status_keys IS
    'Issue status keys this action may run on; empty array = any status. Matched against issue.status at list-filter and run time. Keys, not ids, because keys are immutable and are what issue.status stores.';
