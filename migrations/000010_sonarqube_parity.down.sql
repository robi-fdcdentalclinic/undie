ALTER TABLE oauth_providers DROP CONSTRAINT IF EXISTS oauth_providers_provider_type_check;
ALTER TABLE oauth_providers ADD CONSTRAINT oauth_providers_provider_type_check
    CHECK (provider_type IN ('custom_oauth2', 'oidc', 'github', 'gitlab'));

ALTER TABLE analyses DROP COLUMN IF EXISTS scan_attribution;
ALTER TABLE ce_tasks DROP COLUMN IF EXISTS scan_attribution;

DROP TABLE IF EXISTS arch_org_models;
DROP TABLE IF EXISTS portfolio_issue_history;
DROP TABLE IF EXISTS issue_count_latest;
DROP TABLE IF EXISTS sca_ttr_history;
DROP TABLE IF EXISTS sca_alerts;
DROP TABLE IF EXISTS cbom_reports;
