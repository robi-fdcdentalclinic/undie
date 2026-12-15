-- Migration 000010: CycloneDX/CBOM, SCA alerts & TTR, issue_count_latest, portfolio history, arch_org_models, scan attribution, SAML

-- 1. CBOM / SBOM Reports (CycloneDX 1.4-1.7)
CREATE TABLE IF NOT EXISTS cbom_reports (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id         UUID NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    branch_id          UUID NOT NULL REFERENCES project_branches(id) ON DELETE CASCADE,
    analysis_id        UUID REFERENCES analyses(id) ON DELETE SET NULL,
    bom_format         TEXT NOT NULL DEFAULT 'CycloneDX',
    spec_version       TEXT NOT NULL DEFAULT '1.7',
    serial_number      TEXT NOT NULL DEFAULT '',
    component_count    INT NOT NULL DEFAULT 0,
    crypto_asset_count INT NOT NULL DEFAULT 0,
    algorithms_summary JSONB NOT NULL DEFAULT '{}'::jsonb,
    report_json        JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_cbom_reports_proj_branch ON cbom_reports(project_id, branch_id, created_at DESC);

-- 2. SCA Security Alerts (with PR metadata & CASA CWE mapping)
CREATE TABLE IF NOT EXISTS sca_alerts (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id      UUID NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    branch_id       UUID NOT NULL REFERENCES project_branches(id) ON DELETE CASCADE,
    analysis_id     UUID REFERENCES analyses(id) ON DELETE SET NULL,
    package_name    TEXT NOT NULL,
    package_version TEXT NOT NULL DEFAULT '',
    purl            TEXT NOT NULL DEFAULT '',
    cve_id          TEXT NOT NULL DEFAULT '',
    cwe_ids         TEXT[] NOT NULL DEFAULT '{}',
    casa_category   TEXT NOT NULL DEFAULT '',
    severity        TEXT NOT NULL DEFAULT 'MAJOR',
    status          TEXT NOT NULL DEFAULT 'OPEN' CHECK (status IN ('OPEN', 'RESOLVED', 'DISMISSED')),
    pr_number       TEXT NOT NULL DEFAULT '',
    pr_branch       TEXT NOT NULL DEFAULT '',
    pr_target       TEXT NOT NULL DEFAULT '',
    description     TEXT NOT NULL DEFAULT '',
    resolved_at     TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_sca_alerts_proj_branch ON sca_alerts(project_id, branch_id, status);
CREATE UNIQUE INDEX IF NOT EXISTS idx_sca_alerts_unique_pkg_cve ON sca_alerts(branch_id, package_name, package_version, cve_id);

-- 3. SCA Time-To-Resolution History (windowDays + recent resolution columns)
CREATE TABLE IF NOT EXISTS sca_ttr_history (
    id                    UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id            UUID NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    branch_id             UUID NOT NULL REFERENCES project_branches(id) ON DELETE CASCADE,
    recorded_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    window_days           INT NOT NULL DEFAULT 30,
    avg_ttr_hours         DOUBLE PRECISION NOT NULL DEFAULT 0,
    recent_resolved_count INT NOT NULL DEFAULT 0,
    recent_avg_ttr_hours  DOUBLE PRECISION NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS idx_sca_ttr_history_proj_branch ON sca_ttr_history(project_id, branch_id, recorded_at DESC);

-- 4. Latest Issue Counts per Branch (with CASCADE cleanup on entity deletion)
CREATE TABLE IF NOT EXISTS issue_count_latest (
    branch_id      UUID PRIMARY KEY REFERENCES project_branches(id) ON DELETE CASCADE,
    project_id     UUID NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    open_count     INT NOT NULL DEFAULT 0,
    confirmed_count INT NOT NULL DEFAULT 0,
    reopened_count INT NOT NULL DEFAULT 0,
    deferred_count INT NOT NULL DEFAULT 0,
    resolved_count INT NOT NULL DEFAULT 0,
    closed_count   INT NOT NULL DEFAULT 0,
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_issue_count_latest_project ON issue_count_latest(project_id);

-- 5. Portfolio Issue-Count History Roll-up
CREATE TABLE IF NOT EXISTS portfolio_issue_history (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    portfolio_id   UUID NOT NULL REFERENCES portfolios(id) ON DELETE CASCADE,
    recorded_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    open_count     INT NOT NULL DEFAULT 0,
    resolved_count INT NOT NULL DEFAULT 0,
    deferred_count INT NOT NULL DEFAULT 0,
    blocker_count  INT NOT NULL DEFAULT 0,
    critical_count INT NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS idx_portfolio_issue_history_pf ON portfolio_issue_history(portfolio_id, recorded_at DESC);

-- 6. Architecture Organization Models
CREATE TABLE IF NOT EXISTS arch_org_models (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id       UUID NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    branch_id        UUID NOT NULL REFERENCES project_branches(id) ON DELETE CASCADE,
    analysis_id      UUID REFERENCES analyses(id) ON DELETE SET NULL,
    model_version    TEXT NOT NULL DEFAULT '1.0',
    module_count     INT NOT NULL DEFAULT 0,
    dependency_count INT NOT NULL DEFAULT 0,
    cycle_count      INT NOT NULL DEFAULT 0,
    model_json       JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_arch_org_models_proj_branch ON arch_org_models(project_id, branch_id, created_at DESC);

-- 7. Scan Attribution (Hunter / CI Agent) on CE tasks & analyses
ALTER TABLE ce_tasks ADD COLUMN IF NOT EXISTS scan_attribution JSONB NOT NULL DEFAULT '{}'::jsonb;
ALTER TABLE analyses ADD COLUMN IF NOT EXISTS scan_attribution JSONB NOT NULL DEFAULT '{}'::jsonb;

-- 8. SAML SSO Provider Support
ALTER TABLE oauth_providers DROP CONSTRAINT IF EXISTS oauth_providers_provider_type_check;
ALTER TABLE oauth_providers ADD CONSTRAINT oauth_providers_provider_type_check
    CHECK (provider_type IN ('custom_oauth2', 'oidc', 'github', 'gitlab', 'saml'));
