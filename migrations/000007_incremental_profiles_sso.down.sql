ALTER TABLE oauth_providers
    DROP COLUMN IF EXISTS groups_field;

DROP TABLE IF EXISTS project_quality_profiles;

ALTER TABLE quality_profiles
    DROP COLUMN IF EXISTS parent_id;

ALTER TABLE components
    DROP COLUMN IF EXISTS source_sha256;
