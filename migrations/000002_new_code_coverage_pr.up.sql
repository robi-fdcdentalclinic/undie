-- Phase 2: Line-level coverage, duplication blocks, New Code periods, PR decoration

ALTER TABLE components
    ADD COLUMN covered_lines INTEGER[] NOT NULL DEFAULT '{}',
    ADD COLUMN uncovered_lines INTEGER[] NOT NULL DEFAULT '{}',
    ADD COLUMN duplicated_lines INTEGER[] NOT NULL DEFAULT '{}';

ALTER TABLE projects
    ADD COLUMN new_code_period_type TEXT NOT NULL DEFAULT 'PREVIOUS_VERSION'
        CHECK (new_code_period_type IN ('PREVIOUS_VERSION', 'NUMBER_OF_DAYS', 'REFERENCE_BRANCH')),
    ADD COLUMN new_code_period_value TEXT NOT NULL DEFAULT '';

ALTER TABLE project_branches
    ADD COLUMN pr_number TEXT NOT NULL DEFAULT '',
    ADD COLUMN pr_target_branch TEXT NOT NULL DEFAULT '';

ALTER TABLE ce_tasks
    ADD COLUMN pr_number TEXT NOT NULL DEFAULT '',
    ADD COLUMN pr_target_branch TEXT NOT NULL DEFAULT '';

CREATE TABLE scm_integrations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id UUID NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    provider TEXT NOT NULL CHECK (provider IN ('github', 'gitlab')),
    repo_slug TEXT NOT NULL,
    api_url TEXT NOT NULL DEFAULT '',
    token TEXT NOT NULL DEFAULT '',
    active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (project_id, provider)
);
