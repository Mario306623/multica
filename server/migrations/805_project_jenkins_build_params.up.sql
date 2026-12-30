-- The parameters a build of this project's job is triggered with, as a JSON
-- array of {"name","value"} objects. An empty array means the job takes none,
-- so a run triggers it through /build instead of /buildWithParameters.
ALTER TABLE project_jenkins_binding
    ADD COLUMN IF NOT EXISTS build_params JSONB NOT NULL DEFAULT '[]'::jsonb;
