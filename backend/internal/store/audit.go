package store

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/undie/undie/internal/domain"
)

func (s *Store) RecordAudit(ctx context.Context, actorLogin, action, targetType, targetID string, details any) {
	if actorLogin == "" {
		actorLogin = "system"
	}
	raw := []byte("{}")
	if details != nil {
		if b, err := json.Marshal(details); err == nil {
			raw = b
		}
	}
	_, _ = s.pool.Exec(ctx, `
		INSERT INTO audit_logs (actor_login, action, target_type, target_id, details)
		VALUES ($1, $2, $3, $4, $5)
	`, actorLogin, action, targetType, targetID, raw)
}

func (s *Store) ListAuditLogs(ctx context.Context, actionFilter string, limit int) ([]domain.AuditLog, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id::text, actor_login, action, target_type, target_id, details, created_at
		FROM audit_logs
		WHERE ($1 = '' OR action ILIKE '%' || $1 || '%' ESCAPE '\' OR actor_login ILIKE '%' || $1 || '%' ESCAPE '\')
		ORDER BY created_at DESC
		LIMIT $2
	`, escapeLike(actionFilter), limit)
	if err != nil {
		return nil, fmt.Errorf("listing audit logs: %w", err)
	}
	defer rows.Close()

	list := make([]domain.AuditLog, 0)
	for rows.Next() {
		var a domain.AuditLog
		if err := rows.Scan(&a.ID, &a.ActorLogin, &a.Action, &a.TargetType, &a.TargetID, &a.Details, &a.CreatedAt); err != nil {
			return nil, fmt.Errorf("scanning audit log: %w", err)
		}
		list = append(list, a)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating audit logs: %w", err)
	}
	return list, nil
}

type HousekeepingResult struct {
	PrunedBranches   int64 `json:"prunedBranches"`
	ExpiredTokens    int64 `json:"expiredTokens"`
	PrunedDeliveries int64 `json:"prunedDeliveries"`
	PrunedPayloads   int64 `json:"prunedPayloads"`
}

// RunHousekeeping purges stale non-main PR branches, expired API tokens, and old webhook logs.
func (s *Store) RunHousekeeping(ctx context.Context, branchRetentionDays, deliveryRetentionDays int) (HousekeepingResult, error) {
	var res HousekeepingResult
	if branchRetentionDays <= 0 {
		branchRetentionDays = 30
	}
	if deliveryRetentionDays <= 0 {
		deliveryRetentionDays = 30
	}

	branchCutoff := time.Now().Add(-time.Duration(branchRetentionDays) * 24 * time.Hour)
	tag, err := s.pool.Exec(ctx, `
		DELETE FROM project_branches
		WHERE is_main = FALSE AND pr_number <> '' AND updated_at < $1
	`, branchCutoff)
	if err != nil {
		return res, mapErr(err)
	}
	res.PrunedBranches = tag.RowsAffected()

	tag, err = s.pool.Exec(ctx, `
		DELETE FROM user_tokens WHERE expires_at IS NOT NULL AND expires_at < NOW()
	`)
	if err != nil {
		return res, mapErr(err)
	}
	res.ExpiredTokens = tag.RowsAffected()

	deliveryCutoff := time.Now().Add(-time.Duration(deliveryRetentionDays) * 24 * time.Hour)
	tag, err = s.pool.Exec(ctx, `
		DELETE FROM webhook_deliveries WHERE delivered_at < $1
	`, deliveryCutoff)
	if err != nil {
		return res, mapErr(err)
	}
	res.PrunedDeliveries = tag.RowsAffected()

	payloadCutoff := time.Now().Add(-7 * 24 * time.Hour)
	tag, err = s.pool.Exec(ctx, `
		UPDATE ce_tasks
		SET payload = '{}'::jsonb
		WHERE status IN ('SUCCESS', 'FAILED', 'CANCELED')
		  AND payload <> '{}'::jsonb
		  AND finished_at IS NOT NULL
		  AND finished_at < $1
	`, payloadCutoff)
	if err != nil {
		return res, mapErr(err)
	}
	res.PrunedPayloads = tag.RowsAffected()

	return res, nil
}

// QueueAndRuntimeStats returns counts for Prometheus /metrics exposition.
func (s *Store) QueueAndRuntimeStats(ctx context.Context) (pending, inProgress, success, failed, totalProjects, openIssues int64, err error) {
	err = s.pool.QueryRow(ctx, `
		SELECT
			COUNT(*) FILTER (WHERE status = 'PENDING'),
			COUNT(*) FILTER (WHERE status = 'IN_PROGRESS'),
			COUNT(*) FILTER (WHERE status = 'SUCCESS'),
			COUNT(*) FILTER (WHERE status = 'FAILED')
		FROM ce_tasks
	`).Scan(&pending, &inProgress, &success, &failed)
	if err != nil {
		return
	}
	_ = s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM projects`).Scan(&totalProjects)
	_ = s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM issues WHERE status IN ('OPEN', 'CONFIRMED', 'REOPENED')`).Scan(&openIssues)
	return
}
