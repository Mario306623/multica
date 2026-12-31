-- Per-agent gate for the create-issue assignee picker: false hides the agent
-- when filing a new task (workflow-stage bots run at their own step instead).
-- Ordinary updates keep the column true; only the agent's manager flips it.
ALTER TABLE agent
    ADD COLUMN IF NOT EXISTS assignable_on_create BOOLEAN NOT NULL DEFAULT true;
