DROP TABLE IF EXISTS scm_integrations;

ALTER TABLE ce_tasks
    DROP COLUMN IF EXISTS pr_target_branch,
    DROP COLUMN IF EXISTS pr_number;

ALTER TABLE project_branches
    DROP COLUMN IF EXISTS pr_target_branch,
    DROP COLUMN IF EXISTS pr_number;

ALTER TABLE projects
    DROP COLUMN IF EXISTS new_code_period_value,
    DROP COLUMN IF EXISTS new_code_period_type;

ALTER TABLE components
    DROP COLUMN IF EXISTS duplicated_lines,
    DROP COLUMN IF EXISTS uncovered_lines,
    DROP COLUMN IF EXISTS covered_lines;
