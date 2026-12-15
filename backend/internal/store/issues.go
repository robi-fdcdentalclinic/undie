package store

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/undie/undie/internal/domain"
)

type IssueFilter struct {
	ProjectKey    string
	Branch        string
	Types         []string
	Severities    []string
	Statuses      []string
	HotspotStatus string
	RuleKey       string
	FilePath      string
	Query         string
	ViewerUserID  string
	ViewerIsAdmin bool
	Limit         int
	Offset        int
}

func (s *Store) SearchIssues(ctx context.Context, f IssueFilter) ([]domain.Issue, int, error) {
	if f.Limit <= 0 || f.Limit > 200 {
		f.Limit = 50
	}
	if f.Offset < 0 {
		f.Offset = 0
	}
	enforceVis := f.ProjectKey == ""

	var total int
	err := s.reader().QueryRow(ctx, `
		SELECT COUNT(*)
		FROM issues i
		JOIN projects p ON p.id = i.project_id
		JOIN project_branches b ON b.id = i.branch_id
		WHERE ($1 = '' OR p.key = $1)
		  AND (($2 = '' AND b.is_main = TRUE) OR b.name = $2)
		  AND (COALESCE(array_length($3::text[], 1), 0) = 0 OR i.issue_type = ANY($3::text[]))
		  AND (COALESCE(array_length($4::text[], 1), 0) = 0 OR i.severity = ANY($4::text[]))
		  AND (COALESCE(array_length($5::text[], 1), 0) = 0 OR i.status = ANY($5::text[]))
		  AND ($6 = '' OR i.hotspot_status = $6)
		  AND ($7 = '' OR i.rule_key = $7)
		  AND ($8 = '' OR i.file_path = $8)
		  AND ($9 = '' OR i.message ILIKE '%' || $9 || '%' ESCAPE '\' OR i.file_path ILIKE '%' || $9 || '%' ESCAPE '\' OR i.rule_key ILIKE '%' || $9 || '%' ESCAPE '\')
		  AND (
		    NOT $10
		    OR p.visibility = 'public'
		    OR $11 = TRUE
		    OR ($12 <> '' AND (
		      EXISTS (SELECT 1 FROM project_permissions pp WHERE pp.project_id = p.id AND pp.user_id = $12::uuid)
		      OR EXISTS (
		        SELECT 1 FROM project_group_permissions pgp
		        JOIN user_group_members gm ON gm.group_id = pgp.group_id
		        WHERE pgp.project_id = p.id AND gm.user_id = $12::uuid
		      )
		    ))
		  )
	`, f.ProjectKey, f.Branch, f.Types, f.Severities, f.Statuses, f.HotspotStatus, f.RuleKey, f.FilePath, escapeLike(f.Query), enforceVis, f.ViewerIsAdmin, f.ViewerUserID).Scan(&total)
	if err != nil {
		return nil, 0, fmt.Errorf("counting issues: %w", err)
	}

	rows, err := s.reader().Query(ctx, `
		SELECT i.id::text, i.project_id::text, p.key, i.branch_id::text, i.component_id::text,
		       i.file_path, i.rule_key, r.name, i.issue_type, i.severity, i.clean_code_attribute, i.impacts,
		       i.status, i.resolution,
		       i.hotspot_status, i.message, i.line, i.start_col, i.end_col, i.effort_minutes,
		       i.assignee_id::text, COALESCE(u.login, ''), i.author, i.fingerprint,
		       i.first_analysis_id::text, i.last_analysis_id::text, i.created_at, i.updated_at
		FROM issues i
		JOIN projects p ON p.id = i.project_id
		JOIN project_branches b ON b.id = i.branch_id
		JOIN rules r ON r.key = i.rule_key
		LEFT JOIN users u ON u.id = i.assignee_id
		WHERE ($1 = '' OR p.key = $1)
		  AND (($2 = '' AND b.is_main = TRUE) OR b.name = $2)
		  AND (COALESCE(array_length($3::text[], 1), 0) = 0 OR i.issue_type = ANY($3::text[]))
		  AND (COALESCE(array_length($4::text[], 1), 0) = 0 OR i.severity = ANY($4::text[]))
		  AND (COALESCE(array_length($5::text[], 1), 0) = 0 OR i.status = ANY($5::text[]))
		  AND ($6 = '' OR i.hotspot_status = $6)
		  AND ($7 = '' OR i.rule_key = $7)
		  AND ($8 = '' OR i.file_path = $8)
		  AND ($9 = '' OR i.message ILIKE '%' || $9 || '%' ESCAPE '\' OR i.file_path ILIKE '%' || $9 || '%' ESCAPE '\' OR i.rule_key ILIKE '%' || $9 || '%' ESCAPE '\')
		  AND (
		    NOT $10
		    OR p.visibility = 'public'
		    OR $11 = TRUE
		    OR ($12 <> '' AND (
		      EXISTS (SELECT 1 FROM project_permissions pp WHERE pp.project_id = p.id AND pp.user_id = $12::uuid)
		      OR EXISTS (
		        SELECT 1 FROM project_group_permissions pgp
		        JOIN user_group_members gm ON gm.group_id = pgp.group_id
		        WHERE pgp.project_id = p.id AND gm.user_id = $12::uuid
		      )
		    ))
		  )
		ORDER BY
		  CASE i.severity
		    WHEN 'BLOCKER' THEN 1
		    WHEN 'CRITICAL' THEN 2
		    WHEN 'MAJOR' THEN 3
		    WHEN 'MINOR' THEN 4
		    ELSE 5
		  END,
		  i.created_at DESC
		LIMIT $13 OFFSET $14
	`, f.ProjectKey, f.Branch, f.Types, f.Severities, f.Statuses, f.HotspotStatus, f.RuleKey, f.FilePath, escapeLike(f.Query), enforceVis, f.ViewerIsAdmin, f.ViewerUserID, f.Limit, f.Offset)
	if err != nil {
		return nil, 0, fmt.Errorf("searching issues: %w", err)
	}
	defer rows.Close()

	issues := make([]domain.Issue, 0)
	for rows.Next() {
		var item domain.Issue
		var rawImpacts []byte
		if err := rows.Scan(
			&item.ID, &item.ProjectID, &item.ProjectKey, &item.BranchID, &item.ComponentID,
			&item.FilePath, &item.RuleKey, &item.RuleName, &item.IssueType, &item.Severity, &item.CleanCodeAttribute, &rawImpacts,
			&item.Status, &item.Resolution,
			&item.HotspotStatus, &item.Message, &item.Line, &item.StartCol, &item.EndCol, &item.EffortMinutes,
			&item.AssigneeID, &item.AssigneeLogin, &item.Author, &item.Fingerprint,
			&item.FirstAnalysisID, &item.LastAnalysisID, &item.CreatedAt, &item.UpdatedAt,
		); err != nil {
			return nil, 0, fmt.Errorf("scanning issue: %w", err)
		}
		_ = json.Unmarshal(rawImpacts, &item.Impacts)
		if len(item.Impacts) == 0 {
			_, item.Impacts = DeriveCleanCode(item.IssueType, item.Severity)
		}
		issues = append(issues, item)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterating issues: %w", err)
	}
	return issues, total, nil
}

func (s *Store) SearchIssueFacets(ctx context.Context, f IssueFilter) (domain.IssueFacets, error) {
	facets := domain.IssueFacets{
		Types:      map[string]int{},
		Severities: map[string]int{},
		Statuses:   map[string]int{},
	}
	enforceVis := f.ProjectKey == ""

	rows, err := s.reader().Query(ctx, `
		SELECT i.issue_type, i.severity, i.status, COUNT(*)
		FROM issues i
		JOIN projects p ON p.id = i.project_id
		JOIN project_branches b ON b.id = i.branch_id
		WHERE ($1 = '' OR p.key = $1)
		  AND (($2 = '' AND b.is_main = TRUE) OR b.name = $2)
		  AND i.issue_type <> 'SECURITY_HOTSPOT'
		  AND ($3 = '' OR i.message ILIKE '%' || $3 || '%' ESCAPE '\' OR i.file_path ILIKE '%' || $3 || '%' ESCAPE '\' OR i.rule_key ILIKE '%' || $3 || '%' ESCAPE '\')
		  AND (
		    NOT $4
		    OR p.visibility = 'public'
		    OR $5 = TRUE
		    OR ($6 <> '' AND (
		      EXISTS (SELECT 1 FROM project_permissions pp WHERE pp.project_id = p.id AND pp.user_id = $6::uuid)
		      OR EXISTS (
		        SELECT 1 FROM project_group_permissions pgp
		        JOIN user_group_members gm ON gm.group_id = pgp.group_id
		        WHERE pgp.project_id = p.id AND gm.user_id = $6::uuid
		      )
		    ))
		  )
		GROUP BY i.issue_type, i.severity, i.status
	`, f.ProjectKey, f.Branch, escapeLike(f.Query), enforceVis, f.ViewerIsAdmin, f.ViewerUserID)
	if err != nil {
		return facets, fmt.Errorf("loading issue facets: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var t, sev, st string
		var cnt int
		if err := rows.Scan(&t, &sev, &st, &cnt); err != nil {
			return facets, fmt.Errorf("scanning issue facet: %w", err)
		}
		facets.Types[t] += cnt
		facets.Severities[sev] += cnt
		facets.Statuses[st] += cnt
	}
	return facets, rows.Err()
}

func (s *Store) GetIssue(ctx context.Context, id string) (*domain.Issue, error) {
	var item domain.Issue
	var rawImpacts []byte
	err := s.pool.QueryRow(ctx, `
		SELECT i.id::text, i.project_id::text, p.key, i.branch_id::text, i.component_id::text,
		       i.file_path, i.rule_key, r.name, i.issue_type, i.severity, i.clean_code_attribute, i.impacts,
		       i.status, i.resolution,
		       i.hotspot_status, i.message, i.line, i.start_col, i.end_col, i.effort_minutes,
		       i.assignee_id::text, COALESCE(u.login, ''), i.author, i.fingerprint,
		       i.first_analysis_id::text, i.last_analysis_id::text, i.created_at, i.updated_at
		FROM issues i
		JOIN projects p ON p.id = i.project_id
		JOIN rules r ON r.key = i.rule_key
		LEFT JOIN users u ON u.id = i.assignee_id
		WHERE i.id = $1::uuid
	`, id).Scan(
		&item.ID, &item.ProjectID, &item.ProjectKey, &item.BranchID, &item.ComponentID,
		&item.FilePath, &item.RuleKey, &item.RuleName, &item.IssueType, &item.Severity, &item.CleanCodeAttribute, &rawImpacts,
		&item.Status, &item.Resolution,
		&item.HotspotStatus, &item.Message, &item.Line, &item.StartCol, &item.EndCol, &item.EffortMinutes,
		&item.AssigneeID, &item.AssigneeLogin, &item.Author, &item.Fingerprint,
		&item.FirstAnalysisID, &item.LastAnalysisID, &item.CreatedAt, &item.UpdatedAt,
	)
	if err != nil {
		return nil, mapErr(err)
	}
	_ = json.Unmarshal(rawImpacts, &item.Impacts)
	if len(item.Impacts) == 0 {
		_, item.Impacts = DeriveCleanCode(item.IssueType, item.Severity)
	}
	return &item, nil
}

func (s *Store) recordIssueChange(ctx context.Context, issueID, actorLogin, field, oldVal, newVal string) {
	if oldVal == newVal {
		return
	}
	if actorLogin == "" {
		actorLogin = "system"
	}
	_, _ = s.pool.Exec(ctx, `
		INSERT INTO issue_changelog (issue_id, actor_login, field, old_value, new_value)
		VALUES ($1::uuid, $2, $3, $4, $5)
	`, issueID, actorLogin, field, oldVal, newVal)
}

func (s *Store) ListIssueChangelog(ctx context.Context, issueID string) ([]domain.IssueChangelogEntry, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id::text, issue_id::text, actor_login, field, old_value, new_value, created_at
		FROM issue_changelog
		WHERE issue_id = $1::uuid
		ORDER BY created_at ASC
	`, issueID)
	if err != nil {
		return nil, fmt.Errorf("listing issue changelog: %w", err)
	}
	defer rows.Close()

	list := make([]domain.IssueChangelogEntry, 0)
	for rows.Next() {
		var c domain.IssueChangelogEntry
		if err := rows.Scan(&c.ID, &c.IssueID, &c.ActorLogin, &c.Field, &c.OldValue, &c.NewValue, &c.CreatedAt); err != nil {
			return nil, fmt.Errorf("scanning changelog: %w", err)
		}
		list = append(list, c)
	}
	return list, rows.Err()
}

func (s *Store) TransitionIssue(ctx context.Context, id, transition string, actorLogin ...string) (*domain.Issue, error) {
	var status, resolution string
	switch transition {
	case "confirm":
		status = domain.IssueStatusConfirmed
		resolution = domain.ResolutionNone
	case "resolve":
		status = domain.IssueStatusResolved
		resolution = domain.ResolutionFixed
	case "falsepositive":
		status = domain.IssueStatusResolved
		resolution = domain.ResolutionFalsePositive
	case "wontfix":
		status = domain.IssueStatusResolved
		resolution = domain.ResolutionWontFix
	case "defer":
		status = domain.IssueStatusDeferred
		resolution = domain.ResolutionNone
	case "reopen":
		status = domain.IssueStatusReopened
		resolution = domain.ResolutionNone
	default:
		return nil, fmt.Errorf("%w: unknown transition %q", domain.ErrInvalidInput, transition)
	}

	prev, err := s.GetIssue(ctx, id)
	if err != nil {
		return nil, err
	}

	_, err = s.pool.Exec(ctx, `
		UPDATE issues SET status = $2, resolution = $3, updated_at = NOW()
		WHERE id = $1::uuid
	`, id, status, resolution)
	if err != nil {
		return nil, mapErr(err)
	}

	actor := firstNonEmpty(actorLogin...)
	s.recordIssueChange(ctx, id, actor, "status", prev.Status, status)
	s.recordIssueChange(ctx, id, actor, "resolution", prev.Resolution, resolution)
	if err := reconcileIssueCountLatest(ctx, s.pool, []string{prev.BranchID}); err != nil {
		return nil, err
	}
	return s.GetIssue(ctx, id)
}

func (s *Store) ChangeHotspotStatus(ctx context.Context, id, hotspotStatus, resolution string, actorLogin ...string) (*domain.Issue, error) {
	if hotspotStatus != domain.HotspotToReview && hotspotStatus != domain.HotspotReviewed {
		return nil, fmt.Errorf("%w: invalid hotspot status", domain.ErrInvalidInput)
	}
	prev, err := s.GetIssue(ctx, id)
	if err != nil {
		return nil, err
	}
	issueStatus := domain.IssueStatusOpen
	issueRes := domain.ResolutionNone
	if hotspotStatus == domain.HotspotReviewed {
		issueStatus = domain.IssueStatusResolved
		switch resolution {
		case "SAFE":
			issueRes = domain.ResolutionFalsePositive
		case "FIXED", "":
			issueRes = domain.ResolutionFixed
		default:
			issueRes = domain.ResolutionWontFix
		}
	}

	tag, err := s.pool.Exec(ctx, `
		UPDATE issues
		SET hotspot_status = $2, status = $3, resolution = $4, updated_at = NOW()
		WHERE id = $1::uuid AND issue_type = 'SECURITY_HOTSPOT'
	`, id, hotspotStatus, issueStatus, issueRes)
	if err != nil {
		return nil, mapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return nil, domain.ErrNotFound
	}
	s.recordIssueChange(ctx, id, firstNonEmpty(actorLogin...), "hotspot_status", prev.HotspotStatus, hotspotStatus)
	if err := reconcileIssueCountLatest(ctx, s.pool, []string{prev.BranchID}); err != nil {
		return nil, err
	}
	return s.GetIssue(ctx, id)
}

func (s *Store) AssignIssue(ctx context.Context, id, assigneeLogin string, actorLogin ...string) (*domain.Issue, error) {
	prev, err := s.GetIssue(ctx, id)
	if err != nil {
		return nil, err
	}
	var assigneeID *string
	if assigneeLogin != "" {
		u, err := s.GetUserByLogin(ctx, assigneeLogin)
		if err != nil {
			return nil, err
		}
		assigneeID = &u.ID
	}

	_, err = s.pool.Exec(ctx, `
		UPDATE issues SET assignee_id = $2::uuid, updated_at = NOW()
		WHERE id = $1::uuid
	`, id, assigneeID)
	if err != nil {
		return nil, mapErr(err)
	}
	s.recordIssueChange(ctx, id, firstNonEmpty(actorLogin...), "assignee", prev.AssigneeLogin, assigneeLogin)
	if assigneeID != nil && assigneeLogin != prev.AssigneeLogin {
		s.CreateNotification(ctx, *assigneeID, "issue.assigned", "Issue assigned to you", prev.Message, "/issues")
	}
	return s.GetIssue(ctx, id)
}

func (s *Store) SetIssueSeverity(ctx context.Context, id, severity string, actorLogin ...string) (*domain.Issue, error) {
	if !domain.ValidSeverities[severity] {
		return nil, fmt.Errorf("%w: invalid severity", domain.ErrInvalidInput)
	}
	prev, err := s.GetIssue(ctx, id)
	if err != nil {
		return nil, err
	}
	_, impacts := DeriveCleanCode(prev.IssueType, severity)
	impactsJSON, _ := json.Marshal(impacts)

	_, err = s.pool.Exec(ctx, `
		UPDATE issues SET severity = $2, impacts = $3, updated_at = NOW()
		WHERE id = $1::uuid
	`, id, severity, impactsJSON)
	if err != nil {
		return nil, mapErr(err)
	}
	s.recordIssueChange(ctx, id, firstNonEmpty(actorLogin...), "severity", prev.Severity, severity)
	return s.GetIssue(ctx, id)
}

func (s *Store) BulkUpdateIssues(ctx context.Context, issueIDs []string, transition, severity, assigneeLogin string, setAssignee bool, actorLogin ...string) (int, error) {
	if len(issueIDs) == 0 {
		return 0, nil
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("beginning bulk tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	actor := firstNonEmpty(actorLogin...)
	updated := 0
	if transition != "" {
		var status, resolution string
		switch transition {
		case "confirm":
			status, resolution = domain.IssueStatusConfirmed, domain.ResolutionNone
		case "resolve":
			status, resolution = domain.IssueStatusResolved, domain.ResolutionFixed
		case "falsepositive":
			status, resolution = domain.IssueStatusResolved, domain.ResolutionFalsePositive
		case "wontfix":
			status, resolution = domain.IssueStatusResolved, domain.ResolutionWontFix
		case "defer":
			status, resolution = domain.IssueStatusDeferred, domain.ResolutionNone
		case "reopen":
			status, resolution = domain.IssueStatusReopened, domain.ResolutionNone
		default:
			return 0, fmt.Errorf("%w: unknown transition %q", domain.ErrInvalidInput, transition)
		}
		tag, err := tx.Exec(ctx, `
			UPDATE issues SET status = $2, resolution = $3, updated_at = NOW()
			WHERE id = ANY($1::uuid[])
		`, issueIDs, status, resolution)
		if err != nil {
			return 0, mapErr(err)
		}
		updated = int(tag.RowsAffected())
		for _, id := range issueIDs {
			_, _ = tx.Exec(ctx, `INSERT INTO issue_changelog (issue_id, actor_login, field, old_value, new_value) VALUES ($1::uuid, $2, 'status', '', $3)`, id, actor, status)
		}
		if err := reconcileIssueCountLatestForIssues(ctx, tx, issueIDs); err != nil {
			return 0, err
		}
	}

	if severity != "" {
		if !domain.ValidSeverities[severity] {
			return 0, fmt.Errorf("%w: invalid severity", domain.ErrInvalidInput)
		}
		tag, err := tx.Exec(ctx, `
			UPDATE issues SET severity = $2, updated_at = NOW()
			WHERE id = ANY($1::uuid[])
		`, issueIDs, severity)
		if err != nil {
			return 0, mapErr(err)
		}
		if int(tag.RowsAffected()) > updated {
			updated = int(tag.RowsAffected())
		}
		for _, id := range issueIDs {
			_, _ = tx.Exec(ctx, `INSERT INTO issue_changelog (issue_id, actor_login, field, old_value, new_value) VALUES ($1::uuid, $2, 'severity', '', $3)`, id, actor, severity)
		}
	}

	if setAssignee {
		var assigneeID *string
		if assigneeLogin != "" {
			u, err := s.GetUserByLogin(ctx, assigneeLogin)
			if err != nil {
				return 0, err
			}
			assigneeID = &u.ID
		}
		tag, err := tx.Exec(ctx, `
			UPDATE issues SET assignee_id = $2::uuid, updated_at = NOW()
			WHERE id = ANY($1::uuid[])
		`, issueIDs, assigneeID)
		if err != nil {
			return 0, mapErr(err)
		}
		if int(tag.RowsAffected()) > updated {
			updated = int(tag.RowsAffected())
		}
		for _, id := range issueIDs {
			_, _ = tx.Exec(ctx, `INSERT INTO issue_changelog (issue_id, actor_login, field, old_value, new_value) VALUES ($1::uuid, $2, 'assignee', '', $3)`, id, actor, assigneeLogin)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("committing bulk update: %w", err)
	}
	return updated, nil
}

func (s *Store) AddIssueComment(ctx context.Context, issueID string, authorID *string, authorLogin, body string) (*domain.IssueComment, error) {
	var c domain.IssueComment
	err := s.pool.QueryRow(ctx, `
		INSERT INTO issue_comments (issue_id, author_id, author_login, body)
		VALUES ($1::uuid, $2::uuid, $3, $4)
		RETURNING id::text, issue_id::text, author_id::text, author_login, body, created_at
	`, issueID, authorID, authorLogin, body).Scan(
		&c.ID, &c.IssueID, &c.AuthorID, &c.AuthorLogin, &c.Body, &c.CreatedAt,
	)
	if err != nil {
		return nil, mapErr(err)
	}
	return &c, nil
}

func (s *Store) ListIssueComments(ctx context.Context, issueID string) ([]domain.IssueComment, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id::text, issue_id::text, author_id::text, author_login, body, created_at
		FROM issue_comments
		WHERE issue_id = $1::uuid
		ORDER BY created_at ASC
	`, issueID)
	if err != nil {
		return nil, fmt.Errorf("listing issue comments: %w", err)
	}
	defer rows.Close()

	list := make([]domain.IssueComment, 0)
	for rows.Next() {
		var c domain.IssueComment
		if err := rows.Scan(&c.ID, &c.IssueID, &c.AuthorID, &c.AuthorLogin, &c.Body, &c.CreatedAt); err != nil {
			return nil, fmt.Errorf("scanning comment: %w", err)
		}
		list = append(list, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating comments: %w", err)
	}
	return list, nil
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return "system"
}

type sqlExecer interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
}

func reconcileIssueCountLatest(ctx context.Context, db sqlExecer, branchIDs []string) error {
	if len(branchIDs) == 0 {
		return nil
	}
	_, err := db.Exec(ctx, `
		INSERT INTO issue_count_latest (branch_id, project_id, open_count, confirmed_count, reopened_count, deferred_count, resolved_count, closed_count, updated_at)
		SELECT
			pb.id,
			pb.project_id,
			COUNT(i.id) FILTER (WHERE i.status = 'OPEN'),
			COUNT(i.id) FILTER (WHERE i.status = 'CONFIRMED'),
			COUNT(i.id) FILTER (WHERE i.status = 'REOPENED'),
			COUNT(i.id) FILTER (WHERE i.status = 'DEFERRED'),
			COUNT(i.id) FILTER (WHERE i.status = 'RESOLVED'),
			COUNT(i.id) FILTER (WHERE i.status = 'CLOSED'),
			NOW()
		FROM project_branches pb
		LEFT JOIN issues i ON i.branch_id = pb.id
		WHERE pb.id = ANY($1::uuid[])
		GROUP BY pb.id, pb.project_id
		ON CONFLICT (branch_id) DO UPDATE SET
			open_count = EXCLUDED.open_count,
			confirmed_count = EXCLUDED.confirmed_count,
			reopened_count = EXCLUDED.reopened_count,
			deferred_count = EXCLUDED.deferred_count,
			resolved_count = EXCLUDED.resolved_count,
			closed_count = EXCLUDED.closed_count,
			updated_at = NOW()
	`, branchIDs)
	if err != nil {
		return fmt.Errorf("reconciling issue_count_latest: %w", err)
	}
	return nil
}

func reconcileIssueCountLatestForIssues(ctx context.Context, db sqlExecer, issueIDs []string) error {
	if len(issueIDs) == 0 {
		return nil
	}
	_, err := db.Exec(ctx, `
		INSERT INTO issue_count_latest (branch_id, project_id, open_count, confirmed_count, reopened_count, deferred_count, resolved_count, closed_count, updated_at)
		SELECT
			pb.id,
			pb.project_id,
			COUNT(i.id) FILTER (WHERE i.status = 'OPEN'),
			COUNT(i.id) FILTER (WHERE i.status = 'CONFIRMED'),
			COUNT(i.id) FILTER (WHERE i.status = 'REOPENED'),
			COUNT(i.id) FILTER (WHERE i.status = 'DEFERRED'),
			COUNT(i.id) FILTER (WHERE i.status = 'RESOLVED'),
			COUNT(i.id) FILTER (WHERE i.status = 'CLOSED'),
			NOW()
		FROM project_branches pb
		LEFT JOIN issues i ON i.branch_id = pb.id
		WHERE pb.id IN (SELECT DISTINCT branch_id FROM issues WHERE id = ANY($1::uuid[]))
		GROUP BY pb.id, pb.project_id
		ON CONFLICT (branch_id) DO UPDATE SET
			open_count = EXCLUDED.open_count,
			confirmed_count = EXCLUDED.confirmed_count,
			reopened_count = EXCLUDED.reopened_count,
			deferred_count = EXCLUDED.deferred_count,
			resolved_count = EXCLUDED.resolved_count,
			closed_count = EXCLUDED.closed_count,
			updated_at = NOW()
	`, issueIDs)
	if err != nil {
		return fmt.Errorf("reconciling issue_count_latest for issues: %w", err)
	}
	return nil
}
