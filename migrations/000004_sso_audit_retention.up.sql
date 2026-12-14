-- Phase 4: Custom OAuth2 / OIDC SSO providers, user external identity, and security audit logs

ALTER TABLE users
    ADD COLUMN auth_provider TEXT NOT NULL DEFAULT 'local',
    ADD COLUMN external_subject TEXT NOT NULL DEFAULT '';

CREATE TABLE oauth_providers (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name TEXT NOT NULL UNIQUE,
    display_name TEXT NOT NULL,
    provider_type TEXT NOT NULL DEFAULT 'custom_oauth2'
        CHECK (provider_type IN ('custom_oauth2', 'oidc', 'github', 'gitlab')),
    auth_url TEXT NOT NULL,
    token_url TEXT NOT NULL,
    userinfo_url TEXT NOT NULL,
    client_id TEXT NOT NULL,
    client_secret TEXT NOT NULL DEFAULT '',
    scopes TEXT NOT NULL DEFAULT 'openid profile email',
    login_field TEXT NOT NULL DEFAULT 'preferred_username',
    name_field TEXT NOT NULL DEFAULT 'name',
    email_field TEXT NOT NULL DEFAULT 'email',
    role_field TEXT NOT NULL DEFAULT '',
    admin_role_value TEXT NOT NULL DEFAULT 'admin',
    use_pkce BOOLEAN NOT NULL DEFAULT TRUE,
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE audit_logs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    actor_login TEXT NOT NULL,
    action TEXT NOT NULL,
    target_type TEXT NOT NULL DEFAULT '',
    target_id TEXT NOT NULL DEFAULT '',
    details JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_audit_logs_created ON audit_logs (created_at DESC);
