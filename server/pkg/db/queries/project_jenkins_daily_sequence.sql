-- =========================
-- Project Jenkins daily sequence
-- =========================
-- How many builds of one project's job the platform has already numbered today.
-- One row per project and day.

-- name: NextProjectJenkinsDailySequence :one
-- Hands out the day's next number in one statement, so two claims on the same
-- project never read the same number. The date is the database's current date.
INSERT INTO project_jenkins_daily_sequence (project_id, workspace_id, build_date, last_seq)
VALUES ($1, $2, CURRENT_DATE, 1)
ON CONFLICT (project_id, build_date) DO UPDATE SET
    last_seq   = project_jenkins_daily_sequence.last_seq + 1,
    updated_at = now()
RETURNING last_seq;
