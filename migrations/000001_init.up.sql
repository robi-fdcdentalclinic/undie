-- Core schema for Undie (Go + PostgreSQL)

CREATE EXTENSION IF NOT EXISTS pgcrypto;

CREATE TABLE users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    login TEXT NOT NULL UNIQUE,
    name TEXT NOT NULL,
    email TEXT NOT NULL DEFAULT '',
    password_hash TEXT NOT NULL,
    role TEXT NOT NULL DEFAULT 'user' CHECK (role IN ('admin', 'user')),
    active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE user_tokens (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    token_hash TEXT NOT NULL UNIQUE,
    token_prefix TEXT NOT NULL,
    expires_at TIMESTAMPTZ,
    last_used_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (user_id, name)
);

CREATE TABLE quality_gates (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name TEXT NOT NULL UNIQUE,
    is_default BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE quality_gate_conditions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    gate_id UUID NOT NULL REFERENCES quality_gates(id) ON DELETE CASCADE,
    metric_key TEXT NOT NULL,
    operator TEXT NOT NULL CHECK (operator IN ('GT', 'LT')),
    error_threshold DOUBLE PRECISION NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (gate_id, metric_key)
);

CREATE TABLE quality_profiles (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name TEXT NOT NULL,
    language TEXT NOT NULL,
    is_default BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (name, language)
);

CREATE TABLE rules (
    key TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    severity TEXT NOT NULL DEFAULT 'MAJOR' CHECK (severity IN ('INFO', 'MINOR', 'MAJOR', 'CRITICAL', 'BLOCKER')),
    issue_type TEXT NOT NULL DEFAULT 'CODE_SMELL' CHECK (issue_type IN ('BUG', 'VULNERABILITY', 'CODE_SMELL', 'SECURITY_HOTSPOT')),
    language TEXT NOT NULL DEFAULT 'generic',
    tags TEXT[] NOT NULL DEFAULT '{}',
    remediation_minutes INTEGER NOT NULL DEFAULT 10,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE profile_rules (
    profile_id UUID NOT NULL REFERENCES quality_profiles(id) ON DELETE CASCADE,
    rule_key TEXT NOT NULL REFERENCES rules(key) ON DELETE CASCADE,
    severity_override TEXT CHECK (severity_override IN ('INFO', 'MINOR', 'MAJOR', 'CRITICAL', 'BLOCKER')),
    active BOOLEAN NOT NULL DEFAULT TRUE,
    PRIMARY KEY (profile_id, rule_key)
);

CREATE TABLE projects (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    key TEXT NOT NULL UNIQUE,
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    visibility TEXT NOT NULL DEFAULT 'public' CHECK (visibility IN ('public', 'private')),
    default_branch TEXT NOT NULL DEFAULT 'main',
    quality_gate_id UUID REFERENCES quality_gates(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE project_branches (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id UUID NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    is_main BOOLEAN NOT NULL DEFAULT FALSE,
    last_analysis_id UUID,
    quality_gate_status TEXT NOT NULL DEFAULT 'NONE' CHECK (quality_gate_status IN ('NONE', 'OK', 'ERROR')),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (project_id, name)
);

CREATE TABLE analyses (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id UUID NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    branch_id UUID NOT NULL REFERENCES project_branches(id) ON DELETE CASCADE,
    revision TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT 'SUCCESS' CHECK (status IN ('SUCCESS', 'FAILED')),
    quality_gate_status TEXT NOT NULL DEFAULT 'NONE' CHECK (quality_gate_status IN ('NONE', 'OK', 'ERROR')),
    quality_gate_details JSONB NOT NULL DEFAULT '[]'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE ce_tasks (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id UUID NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    branch_name TEXT NOT NULL DEFAULT 'main',
    task_type TEXT NOT NULL DEFAULT 'REPORT',
    status TEXT NOT NULL DEFAULT 'PENDING' CHECK (status IN ('PENDING', 'IN_PROGRESS', 'SUCCESS', 'FAILED', 'CANCELED')),
    payload JSONB NOT NULL,
    analysis_id UUID REFERENCES analyses(id) ON DELETE SET NULL,
    error_message TEXT NOT NULL DEFAULT '',
    submitted_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    started_at TIMESTAMPTZ,
    finished_at TIMESTAMPTZ
);

CREATE INDEX idx_ce_tasks_status_submitted ON ce_tasks (status, submitted_at);
CREATE INDEX idx_ce_tasks_project ON ce_tasks (project_id, submitted_at DESC);

CREATE TABLE components (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id UUID NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    branch_id UUID NOT NULL REFERENCES project_branches(id) ON DELETE CASCADE,
    key TEXT NOT NULL,
    path TEXT NOT NULL,
    name TEXT NOT NULL,
    qualifier TEXT NOT NULL CHECK (qualifier IN ('TRK', 'DIR', 'FIL')),
    language TEXT NOT NULL DEFAULT '',
    source_text TEXT NOT NULL DEFAULT '',
    lines_count INTEGER NOT NULL DEFAULT 0,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (branch_id, key)
);

CREATE INDEX idx_components_branch_qualifier ON components (branch_id, qualifier, path);

CREATE TABLE measures (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id UUID NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    branch_id UUID NOT NULL REFERENCES project_branches(id) ON DELETE CASCADE,
    analysis_id UUID NOT NULL REFERENCES analyses(id) ON DELETE CASCADE,
    component_id UUID REFERENCES components(id) ON DELETE CASCADE,
    metric_key TEXT NOT NULL,
    value_num DOUBLE PRECISION NOT NULL DEFAULT 0,
    value_text TEXT NOT NULL DEFAULT ''
);

CREATE INDEX idx_measures_analysis_metric ON measures (analysis_id, metric_key);
CREATE INDEX idx_measures_branch_component ON measures (branch_id, component_id, analysis_id DESC);

CREATE TABLE issues (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id UUID NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    branch_id UUID NOT NULL REFERENCES project_branches(id) ON DELETE CASCADE,
    component_id UUID REFERENCES components(id) ON DELETE SET NULL,
    file_path TEXT NOT NULL DEFAULT '',
    rule_key TEXT NOT NULL REFERENCES rules(key) ON DELETE RESTRICT,
    issue_type TEXT NOT NULL CHECK (issue_type IN ('BUG', 'VULNERABILITY', 'CODE_SMELL', 'SECURITY_HOTSPOT')),
    severity TEXT NOT NULL CHECK (severity IN ('INFO', 'MINOR', 'MAJOR', 'CRITICAL', 'BLOCKER')),
    status TEXT NOT NULL DEFAULT 'OPEN' CHECK (status IN ('OPEN', 'CONFIRMED', 'REOPENED', 'RESOLVED', 'CLOSED')),
    resolution TEXT NOT NULL DEFAULT '' CHECK (resolution IN ('', 'FIXED', 'FALSE-POSITIVE', 'WONTFIX')),
    hotspot_status TEXT NOT NULL DEFAULT '' CHECK (hotspot_status IN ('', 'TO_REVIEW', 'REVIEWED')),
    message TEXT NOT NULL,
    line INTEGER NOT NULL DEFAULT 0,
    start_col INTEGER NOT NULL DEFAULT 0,
    end_col INTEGER NOT NULL DEFAULT 0,
    effort_minutes INTEGER NOT NULL DEFAULT 10,
    assignee_id UUID REFERENCES users(id) ON DELETE SET NULL,
    author TEXT NOT NULL DEFAULT '',
    fingerprint TEXT NOT NULL,
    first_analysis_id UUID REFERENCES analyses(id) ON DELETE SET NULL,
    last_analysis_id UUID REFERENCES analyses(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (branch_id, fingerprint)
);

CREATE INDEX idx_issues_branch_status_type ON issues (branch_id, issue_type, status, severity);
CREATE INDEX idx_issues_component ON issues (component_id, line);

CREATE TABLE issue_comments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    issue_id UUID NOT NULL REFERENCES issues(id) ON DELETE CASCADE,
    author_id UUID REFERENCES users(id) ON DELETE SET NULL,
    author_login TEXT NOT NULL DEFAULT 'system',
    body TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE webhooks (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id UUID REFERENCES projects(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    url TEXT NOT NULL,
    secret TEXT NOT NULL DEFAULT '',
    active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE webhook_deliveries (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    webhook_id UUID NOT NULL REFERENCES webhooks(id) ON DELETE CASCADE,
    project_id UUID NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    analysis_id UUID REFERENCES analyses(id) ON DELETE SET NULL,
    status_code INTEGER NOT NULL DEFAULT 0,
    payload JSONB NOT NULL,
    response_body TEXT NOT NULL DEFAULT '',
    success BOOLEAN NOT NULL DEFAULT FALSE,
    delivered_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_webhook_deliveries_webhook ON webhook_deliveries (webhook_id, delivered_at DESC);
