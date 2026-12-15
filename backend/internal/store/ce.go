package store

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/undie/undie/internal/domain"
)

func (s *Store) EnqueueCETask(ctx context.Context, projectID, branchName, taskType string, payload json.RawMessage, scanAttribution ...json.RawMessage) (*domain.CETask, error) {
	if branchName == "" {
		branchName = "main"
	}
	if taskType == "" {
		taskType = "REPORT"
	}
	attr := json.RawMessage(`{}`)
	if len(scanAttribution) > 0 && len(scanAttribution[0]) > 0 {
		attr = scanAttribution[0]
	}
	var t domain.CETask
	var rawAttr []byte
	err := s.pool.QueryRow(ctx, `
		INSERT INTO ce_tasks (project_id, branch_name, task_type, status, payload, scan_attribution)
		VALUES ($1::uuid, $2, $3, 'PENDING', $4, $5::jsonb)
		RETURNING id::text, project_id::text, branch_name, task_type, status, payload, analysis_id::text, error_message, scan_attribution, submitted_at, started_at, finished_at
	`, projectID, branchName, taskType, payload, string(attr)).Scan(
		&t.ID, &t.ProjectID, &t.BranchName, &t.TaskType, &t.Status, &t.Payload, &t.AnalysisID, &t.ErrorMessage, &rawAttr, &t.SubmittedAt, &t.StartedAt, &t.FinishedAt,
	)
	if err != nil {
		return nil, mapErr(err)
	}
	t.ScanAttribution = parseScanAttribution(rawAttr)
	return &t, nil
}

// ClaimNextCETask atomically claims the oldest PENDING task using FOR UPDATE SKIP LOCKED.
func (s *Store) ClaimNextCETask(ctx context.Context) (*domain.CETask, error) {
	var t domain.CETask
	err := s.pool.QueryRow(ctx, `
		UPDATE ce_tasks
		SET status = 'IN_PROGRESS', started_at = NOW()
		WHERE id = (
			SELECT id FROM ce_tasks
			WHERE status = 'PENDING'
			ORDER BY submitted_at ASC
			FOR UPDATE SKIP LOCKED
			LIMIT 1
		)
		RETURNING id::text, project_id::text, branch_name, task_type, status, payload, analysis_id::text, error_message, submitted_at, started_at, finished_at
	`).Scan(
		&t.ID, &t.ProjectID, &t.BranchName, &t.TaskType, &t.Status, &t.Payload, &t.AnalysisID, &t.ErrorMessage, &t.SubmittedAt, &t.StartedAt, &t.FinishedAt,
	)
	if err != nil {
		return nil, mapErr(err)
	}
	return &t, nil
}

func (s *Store) MarkCETaskSuccess(ctx context.Context, taskID, analysisID string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE ce_tasks
		SET status = 'SUCCESS', analysis_id = $2::uuid, payload = '{}'::jsonb, finished_at = NOW()
		WHERE id = $1::uuid
	`, taskID, analysisID)
	return mapErr(err)
}

func (s *Store) MarkCETaskFailed(ctx context.Context, taskID, errMsg string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE ce_tasks
		SET status = 'FAILED', error_message = $2, finished_at = NOW()
		WHERE id = $1::uuid
	`, taskID, errMsg)
	return mapErr(err)
}

func (s *Store) GetCETask(ctx context.Context, id string) (*domain.CETask, error) {
	var t domain.CETask
	var rawAttr []byte
	err := s.reader().QueryRow(ctx, `
		SELECT c.id::text, c.project_id::text, p.key, p.name, c.branch_name, c.task_type, c.status,
		       c.analysis_id::text, c.error_message, c.scan_attribution, c.submitted_at, c.started_at, c.finished_at
		FROM ce_tasks c
		JOIN projects p ON p.id = c.project_id
		WHERE c.id = $1::uuid
	`, id).Scan(
		&t.ID, &t.ProjectID, &t.ProjectKey, &t.ProjectName, &t.BranchName, &t.TaskType, &t.Status,
		&t.AnalysisID, &t.ErrorMessage, &rawAttr, &t.SubmittedAt, &t.StartedAt, &t.FinishedAt,
	)
	if err != nil {
		return nil, mapErr(err)
	}
	t.ScanAttribution = parseScanAttribution(rawAttr)
	return &t, nil
}

// RecoverStaleCETasks requeues tasks left IN_PROGRESS longer than staleAfter after a worker crash.
func (s *Store) RecoverStaleCETasks(ctx context.Context, staleAfter time.Duration) (int64, error) {
	secs := int64(staleAfter.Seconds())
	if secs <= 0 {
		secs = 600
	}
	tag, err := s.pool.Exec(ctx, `
		UPDATE ce_tasks
		SET status = 'PENDING', started_at = NULL
		WHERE status = 'IN_PROGRESS'
		  AND started_at IS NOT NULL
		  AND started_at < NOW() - ($1 * INTERVAL '1 second')
	`, secs)
	if err != nil {
		return 0, mapErr(err)
	}
	return tag.RowsAffected(), nil
}

func (s *Store) ListCEActivity(ctx context.Context, projectKey, status, viewerUserID string, viewerIsAdmin bool) ([]domain.CETask, error) {
	rows, err := s.reader().Query(ctx, `
		SELECT c.id::text, c.project_id::text, p.key, p.name, c.branch_name, c.task_type, c.status,
		       c.analysis_id::text, c.error_message, c.scan_attribution, c.submitted_at, c.started_at, c.finished_at
		FROM ce_tasks c
		JOIN projects p ON p.id = c.project_id
		WHERE ($1 = '' OR p.key = $1)
		  AND ($2 = '' OR c.status = $2)
		  AND (
		    p.visibility = 'public'
		    OR $4 = TRUE
		    OR ($3 <> '' AND (
		      EXISTS (SELECT 1 FROM project_permissions pp WHERE pp.project_id = p.id AND pp.user_id = $3::uuid)
		      OR EXISTS (
		        SELECT 1 FROM project_group_permissions pgp
		        JOIN user_group_members gm ON gm.group_id = pgp.group_id
		        WHERE pgp.project_id = p.id AND gm.user_id = $3::uuid
		      )
		    ))
		  )
		ORDER BY c.submitted_at DESC
		LIMIT 100
	`, projectKey, status, viewerUserID, viewerIsAdmin)
	if err != nil {
		return nil, fmt.Errorf("listing ce activity: %w", err)
	}
	defer rows.Close()

	list := make([]domain.CETask, 0)
	for rows.Next() {
		var t domain.CETask
		var rawAttr []byte
		if err := rows.Scan(
			&t.ID, &t.ProjectID, &t.ProjectKey, &t.ProjectName, &t.BranchName, &t.TaskType, &t.Status,
			&t.AnalysisID, &t.ErrorMessage, &rawAttr, &t.SubmittedAt, &t.StartedAt, &t.FinishedAt,
		); err != nil {
			return nil, fmt.Errorf("scanning ce task: %w", err)
		}
		t.ScanAttribution = parseScanAttribution(rawAttr)
		list = append(list, t)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating ce tasks: %w", err)
	}
	return list, nil
}

func parseScanAttribution(raw []byte) *domain.ScanAttribution {
	if len(raw) == 0 || string(raw) == "{}" {
		return nil
	}
	var a domain.ScanAttribution
	if err := json.Unmarshal(raw, &a); err != nil {
		return nil
	}
	if a.Agent == "" && a.AgentID == "" && a.HunterID == "" && a.Trigger == "" && a.Repository == "" {
		return nil
	}
	return &a
}
