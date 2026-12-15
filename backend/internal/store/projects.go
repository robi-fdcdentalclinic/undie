package store

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/undie/undie/internal/domain"
)

func (s *Store) CreateProject(ctx context.Context, key, name, description, visibility, defaultBranch string) (*domain.Project, error) {
	if visibility == "" {
		visibility = "public"
	}
	if defaultBranch == "" {
		defaultBranch = "main"
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("beginning tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var p domain.Project
	err = tx.QueryRow(ctx, `
		INSERT INTO projects (key, name, description, visibility, default_branch)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id::text, key, name, description, visibility, default_branch, quality_gate_id::text,
		          new_code_period_type, new_code_period_value, created_at, updated_at
	`, key, name, description, visibility, defaultBranch).Scan(
		&p.ID, &p.Key, &p.Name, &p.Description, &p.Visibility, &p.DefaultBranch, &p.QualityGateID,
		&p.NewCodePeriodType, &p.NewCodePeriodValue, &p.CreatedAt, &p.UpdatedAt,
	)
	if err != nil {
		return nil, mapErr(err)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO project_branches (project_id, name, is_main)
		VALUES ($1::uuid, $2, TRUE)
	`, p.ID, defaultBranch); err != nil {
		return nil, mapErr(err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("committing project: %w", err)
	}
	_ = s.ApplyMatchingTemplatesToProject(ctx, p.Key)
	p.QualityGateStatus = domain.QGStatusNone
	p.Metrics = map[string]float64{}
	return &p, nil
}

func (s *Store) EnsureProjectAndBranch(ctx context.Context, key, name, branchName string) (*domain.Project, *domain.ProjectBranch, error) {
	if name == "" {
		name = key
	}
	if branchName == "" {
		branchName = "main"
	}

	p, err := s.GetProjectByKey(ctx, key)
	if err != nil {
		if err != domain.ErrNotFound {
			return nil, nil, err
		}
		if _, err = s.CreateProject(ctx, key, name, "", "public", branchName); err != nil && err != domain.ErrConflict {
			return nil, nil, err
		}
		p, err = s.GetProjectByKey(ctx, key)
		if err != nil {
			return nil, nil, err
		}
	}

	var b domain.ProjectBranch
	err = s.pool.QueryRow(ctx, `
		INSERT INTO project_branches (project_id, name, is_main)
		VALUES ($1::uuid, $2, ($2 = $3))
		ON CONFLICT (project_id, name) DO UPDATE SET updated_at = NOW()
		RETURNING id::text, project_id::text, name, is_main, last_analysis_id::text, quality_gate_status, pr_number, pr_target_branch, updated_at
	`, p.ID, branchName, p.DefaultBranch).Scan(
		&b.ID, &b.ProjectID, &b.Name, &b.IsMain, &b.LastAnalysisID, &b.QualityGateStatus, &b.PRNumber, &b.PRTargetBranch, &b.UpdatedAt,
	)
	if err != nil {
		return nil, nil, mapErr(err)
	}
	return p, &b, nil
}

func (s *Store) GetProjectByKey(ctx context.Context, key string) (*domain.Project, error) {
	var p domain.Project
	var qgName *string
	var lastAnalysisAt *time.Time
	var mainAnalysisID *string

	err := s.pool.QueryRow(ctx, `
		SELECT p.id::text, p.key, p.name, p.description, p.visibility, p.default_branch,
		       p.quality_gate_id::text, COALESCE(qg.name, dqg.name),
		       COALESCE(b.quality_gate_status, 'NONE'),
		       p.new_code_period_type, p.new_code_period_value,
		       b.last_analysis_id::text,
		       a.created_at,
		       p.created_at, p.updated_at
		FROM projects p
		LEFT JOIN quality_gates qg ON qg.id = p.quality_gate_id
		LEFT JOIN quality_gates dqg ON dqg.is_default = TRUE
		LEFT JOIN LATERAL (
			SELECT last_analysis_id, quality_gate_status
			FROM project_branches
			WHERE project_id = p.id
			ORDER BY (is_main AND last_analysis_id IS NOT NULL) DESC,
			         (last_analysis_id IS NOT NULL) DESC,
			         is_main DESC,
			         updated_at DESC
			LIMIT 1
		) b ON TRUE
		LEFT JOIN analyses a ON a.id = b.last_analysis_id
		WHERE p.key = $1
		LIMIT 1
	`, key).Scan(
		&p.ID, &p.Key, &p.Name, &p.Description, &p.Visibility, &p.DefaultBranch,
		&p.QualityGateID, &qgName,
		&p.QualityGateStatus,
		&p.NewCodePeriodType, &p.NewCodePeriodValue,
		&mainAnalysisID,
		&lastAnalysisAt,
		&p.CreatedAt, &p.UpdatedAt,
	)
	if err != nil {
		return nil, mapErr(err)
	}
	if qgName != nil {
		p.QualityGateName = *qgName
	}
	p.LastAnalysisAt = lastAnalysisAt
	p.Metrics = make(map[string]float64)
	if mainAnalysisID != nil {
		m, err := s.GetAnalysisProjectMeasures(ctx, *mainAnalysisID)
		if err == nil {
			p.Metrics = m
		}
	}
	return &p, nil
}

// ProjectFilter narrows project search results with optional multi-value filters.
type ProjectFilter struct {
	Query        string
	QGStatuses   []string
	Visibilities []string
	Keys         []string
}

func (s *Store) ListProjects(ctx context.Context, query, qgFilter string) ([]domain.Project, error) {
	return s.ListProjectsForUser(ctx, &domain.User{Role: "admin"}, query, qgFilter)
}

func (s *Store) ListProjectsForUser(ctx context.Context, user *domain.User, query, qgFilter string) ([]domain.Project, error) {
	var qgStatuses []string
	for _, part := range strings.Split(qgFilter, ",") {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			qgStatuses = append(qgStatuses, trimmed)
		}
	}
	return s.ListProjectsForUserFiltered(ctx, user, ProjectFilter{
		Query:      query,
		QGStatuses: qgStatuses,
	})
}

func (s *Store) ListProjectsForUserFiltered(ctx context.Context, user *domain.User, filter ProjectFilter) ([]domain.Project, error) {
	isAdmin := user != nil && user.Role == "admin"
	userID := ""
	if user != nil {
		userID = user.ID
	}

	rows, err := s.reader().Query(ctx, `
		SELECT p.id::text, p.key, p.name, p.description, p.visibility, p.default_branch,
		       p.quality_gate_id::text, COALESCE(qg.name, dqg.name, 'Undie way'),
		       COALESCE(b.quality_gate_status, 'NONE'),
		       p.new_code_period_type, p.new_code_period_value,
		       b.last_analysis_id::text,
		       a.created_at,
		       p.created_at, p.updated_at
		FROM projects p
		LEFT JOIN quality_gates qg ON qg.id = p.quality_gate_id
		LEFT JOIN quality_gates dqg ON dqg.is_default = TRUE
		LEFT JOIN LATERAL (
			SELECT last_analysis_id, quality_gate_status
			FROM project_branches
			WHERE project_id = p.id
			ORDER BY (is_main AND last_analysis_id IS NOT NULL) DESC,
			         (last_analysis_id IS NOT NULL) DESC,
			         is_main DESC,
			         updated_at DESC
			LIMIT 1
		) b ON TRUE
		LEFT JOIN analyses a ON a.id = b.last_analysis_id
		WHERE ($1 = '' OR p.key ILIKE '%' || $1 || '%' ESCAPE '\' OR p.name ILIKE '%' || $1 || '%' ESCAPE '\')
		  AND (COALESCE(array_length($2::text[], 1), 0) = 0 OR COALESCE(b.quality_gate_status, 'NONE') = ANY($2::text[]))
		  AND (COALESCE(array_length($5::text[], 1), 0) = 0 OR p.visibility = ANY($5::text[]))
		  AND (COALESCE(array_length($6::text[], 1), 0) = 0 OR p.key = ANY($6::text[]))
		  AND (
		    p.visibility = 'public'
		    OR $3 = TRUE
		    OR ($4 <> '' AND (
		      EXISTS (
		        SELECT 1 FROM project_permissions pp
		        WHERE pp.project_id = p.id AND pp.user_id = $4::uuid
		      )
		      OR EXISTS (
		        SELECT 1 FROM project_group_permissions pgp
		        JOIN user_group_members gm ON gm.group_id = pgp.group_id
		        WHERE pgp.project_id = p.id AND gm.user_id = $4::uuid
		      )
		    ))
		  )
		ORDER BY COALESCE(a.created_at, p.updated_at) DESC
	`, escapeLike(filter.Query), filter.QGStatuses, isAdmin, userID, filter.Visibilities, filter.Keys)
	if err != nil {
		return nil, fmt.Errorf("listing projects: %w", err)
	}
	defer rows.Close()

	projects := make([]domain.Project, 0)
	analysisIDs := make([]string, 0)
	analysisToIdx := make(map[string]int)

	for rows.Next() {
		var p domain.Project
		var qgName string
		var lastAnalysisID *string
		if err := rows.Scan(
			&p.ID, &p.Key, &p.Name, &p.Description, &p.Visibility, &p.DefaultBranch,
			&p.QualityGateID, &qgName, &p.QualityGateStatus,
			&p.NewCodePeriodType, &p.NewCodePeriodValue,
			&lastAnalysisID, &p.LastAnalysisAt,
			&p.CreatedAt, &p.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scanning project: %w", err)
		}
		p.QualityGateName = qgName
		p.Metrics = make(map[string]float64)
		idx := len(projects)
		projects = append(projects, p)
		if lastAnalysisID != nil && *lastAnalysisID != "" {
			analysisIDs = append(analysisIDs, *lastAnalysisID)
			analysisToIdx[*lastAnalysisID] = idx
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating projects: %w", err)
	}

	if len(analysisIDs) > 0 {
		mRows, err := s.reader().Query(ctx, `
			SELECT analysis_id::text, metric_key, value_num
			FROM measures
			WHERE component_id IS NULL AND analysis_id = ANY($1::uuid[])
		`, analysisIDs)
		if err != nil {
			return nil, fmt.Errorf("loading project metrics: %w", err)
		}
		defer mRows.Close()

		for mRows.Next() {
			var aid, metric string
			var val float64
			if err := mRows.Scan(&aid, &metric, &val); err != nil {
				return nil, fmt.Errorf("scanning project metric: %w", err)
			}
			if idx, ok := analysisToIdx[aid]; ok {
				projects[idx].Metrics[metric] = val
			}
		}
		if err := mRows.Err(); err != nil {
			return nil, fmt.Errorf("iterating project metrics: %w", err)
		}
	}

	return projects, nil
}

func (s *Store) DeleteProject(ctx context.Context, key string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM projects WHERE key = $1`, key)
	if err != nil {
		return mapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (s *Store) AssignProjectQualityGate(ctx context.Context, projectKey string, gateID *string) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE projects SET quality_gate_id = $2::uuid, updated_at = NOW()
		WHERE key = $1
	`, projectKey, gateID)
	if err != nil {
		return mapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (s *Store) SetProjectNewCodePeriod(ctx context.Context, projectKey, periodType, periodValue string) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE projects
		SET new_code_period_type = $2, new_code_period_value = $3, updated_at = NOW()
		WHERE key = $1
	`, projectKey, periodType, periodValue)
	if err != nil {
		return mapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (s *Store) ListProjectBranches(ctx context.Context, projectKey string) ([]domain.ProjectBranch, error) {
	rows, err := s.reader().Query(ctx, `
		SELECT b.id::text, b.project_id::text, b.name, b.is_main, b.last_analysis_id::text, b.quality_gate_status, b.pr_number, b.pr_target_branch, b.updated_at
		FROM project_branches b
		JOIN projects p ON p.id = b.project_id
		WHERE p.key = $1
		ORDER BY b.is_main DESC, b.updated_at DESC
	`, projectKey)
	if err != nil {
		return nil, fmt.Errorf("listing branches: %w", err)
	}
	defer rows.Close()

	list := make([]domain.ProjectBranch, 0)
	for rows.Next() {
		var b domain.ProjectBranch
		if err := rows.Scan(&b.ID, &b.ProjectID, &b.Name, &b.IsMain, &b.LastAnalysisID, &b.QualityGateStatus, &b.PRNumber, &b.PRTargetBranch, &b.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scanning branch: %w", err)
		}
		list = append(list, b)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating branches: %w", err)
	}
	return list, nil
}

func (s *Store) GetBranch(ctx context.Context, projectKey, branchName string) (*domain.ProjectBranch, error) {
	var b domain.ProjectBranch
	err := s.pool.QueryRow(ctx, `
		SELECT b.id::text, b.project_id::text, b.name, b.is_main, b.last_analysis_id::text, b.quality_gate_status, b.pr_number, b.pr_target_branch, b.updated_at
		FROM project_branches b
		JOIN projects p ON p.id = b.project_id
		WHERE p.key = $1 AND ($2 = '' OR b.name = $2)
		ORDER BY (b.is_main AND b.last_analysis_id IS NOT NULL) DESC,
		         (b.last_analysis_id IS NOT NULL) DESC,
		         b.is_main DESC,
		         b.updated_at DESC
		LIMIT 1
	`, projectKey, branchName).Scan(
		&b.ID, &b.ProjectID, &b.Name, &b.IsMain, &b.LastAnalysisID, &b.QualityGateStatus, &b.PRNumber, &b.PRTargetBranch, &b.UpdatedAt,
	)
	if err != nil {
		return nil, mapErr(err)
	}
	return &b, nil
}

func (s *Store) GetAnalysisProjectMeasures(ctx context.Context, analysisID string) (map[string]float64, error) {
	rows, err := s.reader().Query(ctx, `
		SELECT metric_key, value_num
		FROM measures
		WHERE analysis_id = $1::uuid AND component_id IS NULL
	`, analysisID)
	if err != nil {
		return nil, fmt.Errorf("loading measures: %w", err)
	}
	defer rows.Close()

	out := make(map[string]float64)
	for rows.Next() {
		var k string
		var v float64
		if err := rows.Scan(&k, &v); err != nil {
			return nil, fmt.Errorf("scanning measure: %w", err)
		}
		out[k] = v
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating measures: %w", err)
	}
	return out, nil
}

func (s *Store) ListProjectAnalyses(ctx context.Context, projectKey, branchName string) ([]domain.Analysis, error) {
	rows, err := s.reader().Query(ctx, `
		SELECT a.id::text, a.project_id::text, a.branch_id::text, a.revision, a.status, a.quality_gate_status, a.quality_gate_details, a.created_at
		FROM analyses a
		JOIN projects p ON p.id = a.project_id
		JOIN project_branches b ON b.id = a.branch_id
		WHERE p.key = $1 AND ($2 = '' AND b.is_main = TRUE OR b.name = $2)
		ORDER BY a.created_at DESC
		LIMIT 30
	`, projectKey, branchName)
	if err != nil {
		return nil, fmt.Errorf("listing analyses: %w", err)
	}
	defer rows.Close()

	list := make([]domain.Analysis, 0)
	for rows.Next() {
		var a domain.Analysis
		var rawDetails []byte
		if err := rows.Scan(&a.ID, &a.ProjectID, &a.BranchID, &a.Revision, &a.Status, &a.QualityGateStatus, &rawDetails, &a.CreatedAt); err != nil {
			return nil, fmt.Errorf("scanning analysis: %w", err)
		}
		_ = json.Unmarshal(rawDetails, &a.QualityGateDetails)
		if a.QualityGateDetails == nil {
			a.QualityGateDetails = []domain.QualityGateConditionResult{}
		}
		list = append(list, a)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating analyses: %w", err)
	}
	return list, nil
}

func (s *Store) GetMeasureHistory(ctx context.Context, projectKey, branchName string) ([]map[string]any, error) {
	rows, err := s.reader().Query(ctx, `
		SELECT a.id::text, a.created_at, a.quality_gate_status, m.metric_key, m.value_num
		FROM analyses a
		JOIN projects p ON p.id = a.project_id
		JOIN project_branches b ON b.id = a.branch_id
		LEFT JOIN measures m ON m.analysis_id = a.id AND m.component_id IS NULL
		WHERE p.key = $1 AND ($2 = '' AND b.is_main = TRUE OR b.name = $2)
		ORDER BY a.created_at ASC
	`, projectKey, branchName)
	if err != nil {
		return nil, fmt.Errorf("querying measure history: %w", err)
	}
	defer rows.Close()

	order := make([]string, 0)
	byAnalysis := make(map[string]map[string]any)
	for rows.Next() {
		var aid, qgStatus string
		var createdAt time.Time
		var metricKey *string
		var valueNum *float64
		if err := rows.Scan(&aid, &createdAt, &qgStatus, &metricKey, &valueNum); err != nil {
			return nil, fmt.Errorf("scanning history row: %w", err)
		}
		entry, ok := byAnalysis[aid]
		if !ok {
			entry = map[string]any{
				"analysisId":        aid,
				"date":              createdAt,
				"qualityGateStatus": qgStatus,
				"metrics":           map[string]float64{},
			}
			byAnalysis[aid] = entry
			order = append(order, aid)
		}
		if metricKey != nil && valueNum != nil {
			entry["metrics"].(map[string]float64)[*metricKey] = *valueNum
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating history: %w", err)
	}

	out := make([]map[string]any, 0, len(order))
	for _, aid := range order {
		out = append(out, byAnalysis[aid])
	}
	return out, nil
}

func (s *Store) GetComponentTree(ctx context.Context, projectKey, branchName, query string, qualifiers ...string) ([]domain.Component, error) {
	b, err := s.GetBranch(ctx, projectKey, branchName)
	if err != nil {
		return nil, err
	}

	rows, err := s.reader().Query(ctx, `
		SELECT id::text, project_id::text, branch_id::text, key, path, name, qualifier, language, lines_count,
		       covered_lines, uncovered_lines, duplicated_lines, duplicated_blocks
		FROM components
		WHERE branch_id = $1::uuid
		  AND ($2 = '' OR path ILIKE '%' || $2 || '%' ESCAPE '\' OR name ILIKE '%' || $2 || '%' ESCAPE '\')
		  AND (COALESCE(array_length($3::text[], 1), 0) = 0 OR qualifier = ANY($3::text[]))
		ORDER BY qualifier ASC, path ASC
	`, b.ID, escapeLike(query), qualifiers)
	if err != nil {
		return nil, fmt.Errorf("listing components: %w", err)
	}
	defer rows.Close()

	list := make([]domain.Component, 0)
	compIdx := make(map[string]int)
	for rows.Next() {
		var c domain.Component
		var rawBlocks []byte
		if err := rows.Scan(
			&c.ID, &c.ProjectID, &c.BranchID, &c.Key, &c.Path, &c.Name, &c.Qualifier, &c.Language, &c.LinesCount,
			&c.CoveredLines, &c.UncoveredLines, &c.DuplicatedLines, &rawBlocks,
		); err != nil {
			return nil, fmt.Errorf("scanning component: %w", err)
		}
		_ = json.Unmarshal(rawBlocks, &c.DuplicatedBlocks)
		ensureComponentSlices(&c)
		c.Measures = make(map[string]float64)
		compIdx[c.ID] = len(list)
		list = append(list, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating components: %w", err)
	}

	if b.LastAnalysisID != nil && *b.LastAnalysisID != "" {
		mRows, err := s.reader().Query(ctx, `
			SELECT component_id::text, metric_key, value_num
			FROM measures
			WHERE analysis_id = $1::uuid AND component_id IS NOT NULL
		`, *b.LastAnalysisID)
		if err != nil {
			return nil, fmt.Errorf("loading component measures: %w", err)
		}
		defer mRows.Close()

		for mRows.Next() {
			var cid, mk string
			var val float64
			if err := mRows.Scan(&cid, &mk, &val); err != nil {
				return nil, fmt.Errorf("scanning component measure: %w", err)
			}
			if idx, ok := compIdx[cid]; ok {
				list[idx].Measures[mk] = val
			}
		}
		if err := mRows.Err(); err != nil {
			return nil, fmt.Errorf("iterating component measures: %w", err)
		}
	}

	return list, nil
}

// GetComponentHashes returns path -> source_sha256 for stored files on a branch.
func (s *Store) GetComponentHashes(ctx context.Context, projectKey, branchName string) (map[string]string, error) {
	b, err := s.GetBranch(ctx, projectKey, branchName)
	if err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `
		SELECT path, source_sha256
		FROM components
		WHERE branch_id = $1::uuid AND qualifier = 'FIL' AND source_sha256 <> ''
	`, b.ID)
	if err != nil {
		return nil, fmt.Errorf("listing component hashes: %w", err)
	}
	defer rows.Close()

	hashes := make(map[string]string)
	for rows.Next() {
		var p, sha string
		if err := rows.Scan(&p, &sha); err != nil {
			return nil, fmt.Errorf("scanning component hash: %w", err)
		}
		hashes[p] = sha
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating component hashes: %w", err)
	}
	return hashes, nil
}

func (s *Store) GetComponentSource(ctx context.Context, projectKey, branchName, filePath string) (*domain.Component, []string, error) {
	b, err := s.GetBranch(ctx, projectKey, branchName)
	if err != nil {
		return nil, nil, err
	}

	var c domain.Component
	var rawBlocks []byte
	err = s.pool.QueryRow(ctx, `
		SELECT id::text, project_id::text, branch_id::text, key, path, name, qualifier, language, source_text, lines_count,
		       covered_lines, uncovered_lines, duplicated_lines, duplicated_blocks
		FROM components
		WHERE branch_id = $1::uuid AND (path = $2 OR key = $2)
		LIMIT 1
	`, b.ID, filePath).Scan(
		&c.ID, &c.ProjectID, &c.BranchID, &c.Key, &c.Path, &c.Name, &c.Qualifier, &c.Language, &c.SourceText, &c.LinesCount,
		&c.CoveredLines, &c.UncoveredLines, &c.DuplicatedLines, &rawBlocks,
	)
	if err != nil {
		return nil, nil, mapErr(err)
	}
	_ = json.Unmarshal(rawBlocks, &c.DuplicatedBlocks)
	ensureComponentSlices(&c)
	c.Measures = make(map[string]float64)
	if b.LastAnalysisID != nil && *b.LastAnalysisID != "" {
		if mRows, mErr := s.pool.Query(ctx, `SELECT metric_key, value_num FROM measures WHERE analysis_id = $1::uuid AND component_id = $2::uuid`, *b.LastAnalysisID, c.ID); mErr == nil {
			for mRows.Next() {
				var mk string
				var val float64
				if mRows.Scan(&mk, &val) == nil {
					c.Measures[mk] = val
				}
			}
			mRows.Close()
		}
	}
	lines := strings.Split(strings.ReplaceAll(c.SourceText, "\r\n", "\n"), "\n")
	return &c, lines, nil
}

func (s *Store) DeleteProjectBranch(ctx context.Context, projectKey, branchName string) error {
	b, err := s.GetBranch(ctx, projectKey, branchName)
	if err != nil {
		return err
	}
	if b.Name != branchName {
		return domain.ErrNotFound
	}
	if b.IsMain {
		return fmt.Errorf("%w: cannot delete the main branch", domain.ErrInvalidInput)
	}
	tag, err := s.pool.Exec(ctx, `DELETE FROM project_branches WHERE id = $1::uuid`, b.ID)
	if err != nil {
		return mapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (s *Store) CompareProjectBranches(ctx context.Context, projectKey, sourceBranch, targetBranch string) (*domain.BranchComparison, error) {
	src, err := s.GetBranch(ctx, projectKey, sourceBranch)
	if err != nil {
		return nil, err
	}
	dst, err := s.GetBranch(ctx, projectKey, targetBranch)
	if err != nil {
		return nil, err
	}

	srcMeasures := map[string]float64{}
	if src.LastAnalysisID != nil && *src.LastAnalysisID != "" {
		if m, err := s.GetAnalysisProjectMeasures(ctx, *src.LastAnalysisID); err == nil {
			srcMeasures = m
		}
	}
	dstMeasures := map[string]float64{}
	if dst.LastAnalysisID != nil && *dst.LastAnalysisID != "" {
		if m, err := s.GetAnalysisProjectMeasures(ctx, *dst.LastAnalysisID); err == nil {
			dstMeasures = m
		}
	}

	delta := map[string]float64{}
	for _, k := range []string{"bugs", "vulnerabilities", "code_smells", "security_hotspots_to_review", "coverage", "duplicated_lines_density", "complexity", "ncloc"} {
		delta[k] = srcMeasures[k] - dstMeasures[k]
	}

	return &domain.BranchComparison{
		ProjectKey:   projectKey,
		SourceBranch: src.Name,
		TargetBranch: dst.Name,
		Source:       srcMeasures,
		Target:       dstMeasures,
		Delta:        delta,
	}, nil
}

func ensureComponentSlices(c *domain.Component) {
	if c.CoveredLines == nil {
		c.CoveredLines = []int{}
	}
	if c.UncoveredLines == nil {
		c.UncoveredLines = []int{}
	}
	if c.DuplicatedLines == nil {
		c.DuplicatedLines = []int{}
	}
	if c.DuplicatedBlocks == nil {
		c.DuplicatedBlocks = []domain.DuplicatedBlock{}
	}
}
