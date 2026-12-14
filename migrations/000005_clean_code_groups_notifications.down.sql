DROP TABLE IF EXISTS notifications;

ALTER TABLE scm_integrations
    DROP CONSTRAINT IF EXISTS scm_integrations_provider_check;
ALTER TABLE scm_integrations
    ADD CONSTRAINT scm_integrations_provider_check
    CHECK (provider IN ('github', 'gitlab'));

DROP TABLE IF EXISTS permission_template_entries;
DROP TABLE IF EXISTS permission_templates;
DROP TABLE IF EXISTS project_group_permissions;
DROP TABLE IF EXISTS user_group_members;
DROP TABLE IF EXISTS user_groups;
DROP TABLE IF EXISTS issue_changelog;

ALTER TABLE issues
    DROP COLUMN IF EXISTS impacts,
    DROP COLUMN IF EXISTS clean_code_attribute;

ALTER TABLE rules
    DROP COLUMN IF EXISTS owasp_categories,
    DROP COLUMN IF EXISTS cwe_ids,
    DROP COLUMN IF EXISTS compliant_example,
    DROP COLUMN IF EXISTS noncompliant_example,
    DROP COLUMN IF EXISTS how_to_fix,
    DROP COLUMN IF EXISTS why_issue,
    DROP COLUMN IF EXISTS impacts,
    DROP COLUMN IF EXISTS clean_code_attribute;
