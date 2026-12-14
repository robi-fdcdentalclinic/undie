-- Phase 5: Clean Code taxonomy, rich rule education, issue changelog, user groups,
-- permission templates, Bitbucket/Azure DevOps PR decoration, and notifications

ALTER TABLE rules
    ADD COLUMN clean_code_attribute TEXT NOT NULL DEFAULT 'CONVENTIONAL',
    ADD COLUMN impacts JSONB NOT NULL DEFAULT '[]'::jsonb,
    ADD COLUMN why_issue TEXT NOT NULL DEFAULT '',
    ADD COLUMN how_to_fix TEXT NOT NULL DEFAULT '',
    ADD COLUMN noncompliant_example TEXT NOT NULL DEFAULT '',
    ADD COLUMN compliant_example TEXT NOT NULL DEFAULT '',
    ADD COLUMN cwe_ids TEXT[] NOT NULL DEFAULT '{}',
    ADD COLUMN owasp_categories TEXT[] NOT NULL DEFAULT '{}';

ALTER TABLE issues
    ADD COLUMN clean_code_attribute TEXT NOT NULL DEFAULT 'CONVENTIONAL',
    ADD COLUMN impacts JSONB NOT NULL DEFAULT '[]'::jsonb;

CREATE TABLE issue_changelog (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    issue_id UUID NOT NULL REFERENCES issues(id) ON DELETE CASCADE,
    actor_login TEXT NOT NULL DEFAULT 'system',
    field TEXT NOT NULL,
    old_value TEXT NOT NULL DEFAULT '',
    new_value TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_issue_changelog_issue ON issue_changelog (issue_id, created_at ASC);

CREATE TABLE user_groups (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name TEXT NOT NULL UNIQUE,
    description TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE user_group_members (
    group_id UUID NOT NULL REFERENCES user_groups(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    PRIMARY KEY (group_id, user_id)
);

CREATE TABLE project_group_permissions (
    project_id UUID NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    group_id UUID NOT NULL REFERENCES user_groups(id) ON DELETE CASCADE,
    permission TEXT NOT NULL CHECK (permission IN ('browse', 'scan', 'issueadmin', 'admin')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (project_id, group_id, permission)
);

CREATE TABLE permission_templates (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name TEXT NOT NULL UNIQUE,
    project_key_pattern TEXT NOT NULL DEFAULT '.*',
    description TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE permission_template_entries (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    template_id UUID NOT NULL REFERENCES permission_templates(id) ON DELETE CASCADE,
    target_type TEXT NOT NULL CHECK (target_type IN ('user', 'group')),
    target_name TEXT NOT NULL,
    permission TEXT NOT NULL CHECK (permission IN ('browse', 'scan', 'issueadmin', 'admin')),
    UNIQUE (template_id, target_type, target_name, permission)
);

ALTER TABLE scm_integrations
    DROP CONSTRAINT IF EXISTS scm_integrations_provider_check;
ALTER TABLE scm_integrations
    ADD CONSTRAINT scm_integrations_provider_check
    CHECK (provider IN ('github', 'gitlab', 'bitbucket', 'azure_devops'));

CREATE TABLE notifications (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    kind TEXT NOT NULL,
    title TEXT NOT NULL,
    body TEXT NOT NULL DEFAULT '',
    link TEXT NOT NULL DEFAULT '',
    read BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_notifications_user ON notifications (user_id, read, created_at DESC);
