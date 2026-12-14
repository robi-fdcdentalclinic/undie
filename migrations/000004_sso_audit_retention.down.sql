DROP TABLE IF EXISTS audit_logs;
DROP TABLE IF EXISTS oauth_providers;

ALTER TABLE users
    DROP COLUMN IF EXISTS external_subject,
    DROP COLUMN IF EXISTS auth_provider;
