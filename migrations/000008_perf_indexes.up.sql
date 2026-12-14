CREATE INDEX IF NOT EXISTS idx_issues_branch_status_severity
    ON issues (branch_id, status, severity);

CREATE INDEX IF NOT EXISTS idx_analyses_branch_created
    ON analyses (branch_id, created_at DESC);

CREATE INDEX IF NOT EXISTS idx_user_group_members_user
    ON user_group_members (user_id, group_id);
