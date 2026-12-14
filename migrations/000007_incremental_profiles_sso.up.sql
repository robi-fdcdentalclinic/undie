-- Incremental source hashes, profile inheritance/project mapping, and OAuth group claim sync.

ALTER TABLE components
    ADD COLUMN IF NOT EXISTS source_sha256 TEXT NOT NULL DEFAULT '';

ALTER TABLE quality_profiles
    ADD COLUMN IF NOT EXISTS parent_id UUID REFERENCES quality_profiles(id) ON DELETE SET NULL;

CREATE TABLE IF NOT EXISTS project_quality_profiles (
    project_id UUID NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    language   TEXT NOT NULL,
    profile_id UUID NOT NULL REFERENCES quality_profiles(id) ON DELETE CASCADE,
    PRIMARY KEY (project_id, language)
);

ALTER TABLE oauth_providers
    ADD COLUMN IF NOT EXISTS groups_field TEXT NOT NULL DEFAULT '';
