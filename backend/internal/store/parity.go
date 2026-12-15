package store

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/undie/undie/internal/domain"
)

func (s *Store) resolveProjectAndBranch(ctx context.Context, projectKey, branch string) (projectID, branchID, branchName string, err error) {
	err = s.reader().QueryRow(ctx, `
		SELECT p.id::text, pb.id::text, pb.name
		FROM projects p
		JOIN project_branches pb ON pb.project_id = p.id
		WHERE p.key = $1
		  AND pb.name = CASE WHEN $2 = '' THEN p.default_branch ELSE $2 END
	`, projectKey, branch).Scan(&projectID, &branchID, &branchName)
	if err != nil {
		return "", "", "", mapErr(err)
	}
	return projectID, branchID, branchName, nil
}

// GetResolutionHistory computes MTTR and resolution counts for a project branch over windowDays.
func (s *Store) GetResolutionHistory(ctx context.Context, projectKey, branch string, windowDays int) (*domain.ResolutionHistory, error) {
	if windowDays <= 0 {
		windowDays = 30
	}
	_, branchID, branchName, err := s.resolveProjectAndBranch(ctx, projectKey, branch)
	if err != nil {
		return nil, err
	}
	since := time.Now().UTC().Add(-time.Duration(windowDays) * 24 * time.Hour)
	out := &domain.ResolutionHistory{
		ProjectKey: projectKey,
		Branch:     branchName,
		WindowDays: windowDays,
		Since:      since,
	}

	err = s.reader().QueryRow(ctx, `
		SELECT
			COUNT(*) FILTER (WHERE status IN ('RESOLVED', 'CLOSED')),
			COUNT(*) FILTER (WHERE status IN ('RESOLVED', 'CLOSED') AND updated_at >= $2),
			COALESCE(AVG(EXTRACT(EPOCH FROM (updated_at - created_at)) / 3600.0) FILTER (WHERE status IN ('RESOLVED', 'CLOSED')), 0),
			COALESCE(AVG(EXTRACT(EPOCH FROM (updated_at - created_at)) / 3600.0) FILTER (WHERE status IN ('RESOLVED', 'CLOSED') AND updated_at >= $2), 0),
			COALESCE(PERCENTILE_CONT(0.5) WITHIN GROUP (ORDER BY EXTRACT(EPOCH FROM (updated_at - created_at)) / 3600.0) FILTER (WHERE status IN ('RESOLVED', 'CLOSED')), 0),
			COUNT(*) FILTER (WHERE status IN ('OPEN', 'CONFIRMED', 'REOPENED')),
			COUNT(*) FILTER (WHERE status = 'DEFERRED')
		FROM issues
		WHERE branch_id = $1::uuid
	`, branchID, since).Scan(
		&out.TotalResolved,
		&out.WindowResolved,
		&out.AvgMTTRHours,
		&out.WindowAvgMTTRHours,
		&out.MedianMTTRHours,
		&out.OpenCount,
		&out.DeferredCount,
	)
	if err != nil {
		return nil, fmt.Errorf("querying resolution history: %w", err)
	}
	return out, nil
}

func (s *Store) ListSCAAlerts(ctx context.Context, projectKey, branch, status string) ([]domain.SCAAlert, error) {
	_, branchID, _, err := s.resolveProjectAndBranch(ctx, projectKey, branch)
	if err != nil {
		return nil, err
	}
	rows, err := s.reader().Query(ctx, `
		SELECT id::text, project_id::text, branch_id::text, COALESCE(analysis_id::text, ''),
		       package_name, package_version, purl, cve_id, cwe_ids, casa_category,
		       severity, status, pr_number, pr_branch, pr_target, description,
		       resolved_at, created_at, updated_at
		FROM sca_alerts
		WHERE branch_id = $1::uuid
		  AND ($2 = '' OR status = $2)
		ORDER BY created_at DESC
		LIMIT 200
	`, branchID, status)
	if err != nil {
		return nil, fmt.Errorf("listing sca alerts: %w", err)
	}
	defer rows.Close()

	out := make([]domain.SCAAlert, 0)
	for rows.Next() {
		var a domain.SCAAlert
		if err := rows.Scan(
			&a.ID, &a.ProjectID, &a.BranchID, &a.SnapshotID,
			&a.PackageName, &a.PackageVersion, &a.PURL, &a.CVEID, &a.CWEIDs, &a.CASACategory,
			&a.Severity, &a.Status, &a.PRNumber, &a.PRBranch, &a.PRTarget, &a.Description,
			&a.ResolvedAt, &a.CreatedAt, &a.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scanning sca alert: %w", err)
		}
		if a.CWEIDs == nil {
			a.CWEIDs = []string{}
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Store) GetSCATTRHistory(ctx context.Context, projectKey, branch string, windowDays int) ([]domain.SCATTRHistoryPoint, error) {
	if windowDays <= 0 {
		windowDays = 30
	}
	_, branchID, _, err := s.resolveProjectAndBranch(ctx, projectKey, branch)
	if err != nil {
		return nil, err
	}
	since := time.Now().UTC().Add(-time.Duration(windowDays) * 24 * time.Hour)
	rows, err := s.reader().Query(ctx, `
		SELECT id::text, recorded_at, window_days, avg_ttr_hours, recent_resolved_count, recent_avg_ttr_hours
		FROM sca_ttr_history
		WHERE branch_id = $1::uuid AND recorded_at >= $2
		ORDER BY recorded_at ASC
		LIMIT 200
	`, branchID, since)
	if err != nil {
		return nil, fmt.Errorf("querying sca_ttr_history: %w", err)
	}
	defer rows.Close()

	out := make([]domain.SCATTRHistoryPoint, 0)
	for rows.Next() {
		var p domain.SCATTRHistoryPoint
		if err := rows.Scan(&p.ID, &p.RecordedAt, &p.WindowDays, &p.AvgTTRHours, &p.RecentResolvedCount, &p.RecentAvgTTRHours); err != nil {
			return nil, fmt.Errorf("scanning sca_ttr_history: %w", err)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) ListCBOMReports(ctx context.Context, projectKey, branch string) ([]domain.CBOMReport, error) {
	_, branchID, _, err := s.resolveProjectAndBranch(ctx, projectKey, branch)
	if err != nil {
		return nil, err
	}
	rows, err := s.reader().Query(ctx, `
		SELECT id::text, project_id::text, branch_id::text, COALESCE(analysis_id::text, ''),
		       bom_format, spec_version, serial_number, component_count, crypto_asset_count, algorithms_summary, created_at
		FROM cbom_reports
		WHERE branch_id = $1::uuid
		ORDER BY created_at DESC
		LIMIT 25
	`, branchID)
	if err != nil {
		return nil, fmt.Errorf("listing cbom_reports: %w", err)
	}
	defer rows.Close()

	out := make([]domain.CBOMReport, 0)
	for rows.Next() {
		var r domain.CBOMReport
		var algoRaw []byte
		if err := rows.Scan(
			&r.ID, &r.ProjectID, &r.BranchID, &r.SnapshotID,
			&r.BOMFormat, &r.SpecVersion, &r.SerialNumber, &r.ComponentCount, &r.CryptoAssetCount, &algoRaw, &r.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scanning cbom_report: %w", err)
		}
		r.AlgorithmsSummary = map[string]int{}
		_ = json.Unmarshal(algoRaw, &r.AlgorithmsSummary)
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) ListArchOrgModels(ctx context.Context, projectKey, branch string) ([]domain.ArchOrgModel, error) {
	_, branchID, _, err := s.resolveProjectAndBranch(ctx, projectKey, branch)
	if err != nil {
		return nil, err
	}
	rows, err := s.reader().Query(ctx, `
		SELECT id::text, project_id::text, branch_id::text, COALESCE(analysis_id::text, ''),
		       model_version, module_count, dependency_count, cycle_count, model_json, created_at
		FROM arch_org_models
		WHERE branch_id = $1::uuid
		ORDER BY created_at DESC
		LIMIT 25
	`, branchID)
	if err != nil {
		return nil, fmt.Errorf("listing arch_org_models: %w", err)
	}
	defer rows.Close()

	out := make([]domain.ArchOrgModel, 0)
	for rows.Next() {
		var m domain.ArchOrgModel
		if err := rows.Scan(&m.ID, &m.ProjectID, &m.BranchID, &m.SnapshotID, &m.ModelVersion, &m.ModuleCount, &m.DependencyCount, &m.CycleCount, &m.ModelJSON, &m.CreatedAt); err != nil {
			return nil, fmt.Errorf("scanning arch_org_model: %w", err)
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// BranchIssueCounts holds the latest per-status issue counts for a branch from issue_count_latest.
type BranchIssueCounts struct {
	Open      int `json:"open"`
	Confirmed int `json:"confirmed"`
	Reopened  int `json:"reopened"`
	Deferred  int `json:"deferred"`
	Resolved  int `json:"resolved"`
	Closed    int `json:"closed"`
}

// GetBranchIssueCounts reads the precomputed counts from issue_count_latest, falling back to live counts if absent.
func (s *Store) GetBranchIssueCounts(ctx context.Context, branchID string) (*BranchIssueCounts, error) {
	var c BranchIssueCounts
	err := s.reader().QueryRow(ctx, `
		SELECT open_count, confirmed_count, reopened_count, deferred_count, resolved_count, closed_count
		FROM issue_count_latest
		WHERE branch_id = $1::uuid
	`, branchID).Scan(&c.Open, &c.Confirmed, &c.Reopened, &c.Deferred, &c.Resolved, &c.Closed)
	if err == nil {
		return &c, nil
	}
	err = s.reader().QueryRow(ctx, `
		SELECT
			COUNT(*) FILTER (WHERE status = 'OPEN'),
			COUNT(*) FILTER (WHERE status = 'CONFIRMED'),
			COUNT(*) FILTER (WHERE status = 'REOPENED'),
			COUNT(*) FILTER (WHERE status = 'DEFERRED'),
			COUNT(*) FILTER (WHERE status = 'RESOLVED'),
			COUNT(*) FILTER (WHERE status = 'CLOSED')
		FROM issues
		WHERE branch_id = $1::uuid
	`, branchID).Scan(&c.Open, &c.Confirmed, &c.Reopened, &c.Deferred, &c.Resolved, &c.Closed)
	if err != nil {
		return nil, mapErr(err)
	}
	return &c, nil
}

// CanBrowsePortfolio verifies the portfolio exists and is visible to user (public projects or explicit browse access).
func (s *Store) CanBrowsePortfolio(ctx context.Context, portfolioKey string, user *domain.User) error {
	var pfID string
	if err := s.reader().QueryRow(ctx, `SELECT id::text FROM portfolios WHERE key = $1`, portfolioKey).Scan(&pfID); err != nil {
		return mapErr(err)
	}
	if user != nil && user.Role == "admin" {
		return nil
	}
	var totalProjects, visibleProjects int
	uid := ""
	if user != nil {
		uid = user.ID
	}
	err := s.reader().QueryRow(ctx, `
		SELECT
			COUNT(*),
			COUNT(*) FILTER (
				WHERE p.visibility = 'public'
				   OR ($2 <> '' AND EXISTS (
				       SELECT 1 FROM project_permissions pp
				       WHERE pp.project_id = p.id AND pp.user_id = $2::uuid
				   ))
			)
		FROM portfolio_projects pf
		JOIN projects p ON p.id = pf.project_id
		WHERE pf.portfolio_id = $1::uuid
	`, pfID, uid).Scan(&totalProjects, &visibleProjects)
	if err != nil {
		return mapErr(err)
	}
	if totalProjects > 0 && visibleProjects == 0 {
		return domain.ErrForbidden
	}
	return nil
}

func (s *Store) GetPortfolioHistory(ctx context.Context, portfolioKey string) ([]domain.PortfolioHistoryPoint, error) {
	rows, err := s.reader().Query(ctx, `
		SELECT h.id::text, h.portfolio_id::text, h.recorded_at, h.open_count, h.resolved_count, h.deferred_count, h.blocker_count, h.critical_count
		FROM portfolio_issue_history h
		JOIN portfolios p ON p.id = h.portfolio_id
		WHERE p.key = $1
		ORDER BY h.recorded_at ASC
		LIMIT 200
	`, portfolioKey)
	if err != nil {
		return nil, fmt.Errorf("querying portfolio_issue_history: %w", err)
	}
	defer rows.Close()

	out := make([]domain.PortfolioHistoryPoint, 0)
	for rows.Next() {
		var pt domain.PortfolioHistoryPoint
		if err := rows.Scan(&pt.ID, &pt.PortfolioID, &pt.RecordedAt, &pt.OpenCount, &pt.ResolvedCount, &pt.DeferredCount, &pt.BlockerCount, &pt.CriticalCount); err != nil {
			return nil, fmt.Errorf("scanning portfolio_issue_history: %w", err)
		}
		out = append(out, pt)
	}
	return out, rows.Err()
}

// GetCWETop25Counts aggregates open issue CWEs (from rules) and open SCA alert CWEs for a branch.
func (s *Store) GetCWETop25Counts(ctx context.Context, projectKey, branch string) (map[string]int, map[string]int, string, error) {
	_, branchID, branchName, err := s.resolveProjectAndBranch(ctx, projectKey, branch)
	if err != nil {
		return nil, nil, "", err
	}
	issueCounts := map[string]int{}
	rows, err := s.reader().Query(ctx, `
		SELECT cwe, COUNT(*)
		FROM issues i
		JOIN rules r ON r.key = i.rule_key
		CROSS JOIN LATERAL unnest(r.cwe_ids) AS cwe
		WHERE i.branch_id = $1::uuid
		  AND i.status IN ('OPEN', 'CONFIRMED', 'REOPENED')
		GROUP BY cwe
	`, branchID)
	if err != nil {
		return nil, nil, "", fmt.Errorf("querying issue CWE counts: %w", err)
	}
	for rows.Next() {
		var cwe string
		var cnt int
		if rows.Scan(&cwe, &cnt) == nil {
			issueCounts[cwe] += cnt
		}
	}
	rows.Close()

	scaCounts := map[string]int{}
	sRows, err := s.reader().Query(ctx, `
		SELECT cwe, COUNT(*)
		FROM sca_alerts a
		CROSS JOIN LATERAL unnest(a.cwe_ids) AS cwe
		WHERE a.branch_id = $1::uuid
		  AND a.status = 'OPEN'
		GROUP BY cwe
	`, branchID)
	if err != nil {
		return nil, nil, "", fmt.Errorf("querying sca CWE counts: %w", err)
	}
	for sRows.Next() {
		var cwe string
		var cnt int
		if sRows.Scan(&cwe, &cnt) == nil {
			scaCounts[cwe] += cnt
		}
	}
	sRows.Close()

	return issueCounts, scaCounts, branchName, nil
}
