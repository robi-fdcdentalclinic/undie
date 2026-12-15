package store

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/undie/undie/internal/auth"
	"github.com/undie/undie/internal/domain"
)

func (s *Store) ListWebhooks(ctx context.Context, projectID *string) ([]domain.Webhook, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id::text, project_id::text, name, url, (secret <> '') AS has_secret, active, created_at
		FROM webhooks
		WHERE ($1::uuid IS NULL OR project_id = $1::uuid OR project_id IS NULL)
		ORDER BY created_at DESC
	`, projectID)
	if err != nil {
		return nil, fmt.Errorf("listing webhooks: %w", err)
	}
	defer rows.Close()

	list := make([]domain.Webhook, 0)
	for rows.Next() {
		var w domain.Webhook
		if err := rows.Scan(&w.ID, &w.ProjectID, &w.Name, &w.URL, &w.HasSecret, &w.Active, &w.CreatedAt); err != nil {
			return nil, fmt.Errorf("scanning webhook: %w", err)
		}
		list = append(list, w)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating webhooks: %w", err)
	}
	return list, nil
}

func (s *Store) ListActiveWebhooksForProject(ctx context.Context, projectID string) ([]domain.Webhook, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id::text, project_id::text, name, url, secret, active, created_at
		FROM webhooks
		WHERE active = TRUE AND (project_id = $1::uuid OR project_id IS NULL)
	`, projectID)
	if err != nil {
		return nil, fmt.Errorf("listing project webhooks: %w", err)
	}
	defer rows.Close()

	list := make([]domain.Webhook, 0)
	for rows.Next() {
		var w domain.Webhook
		var encSecret string
		if err := rows.Scan(&w.ID, &w.ProjectID, &w.Name, &w.URL, &encSecret, &w.Active, &w.CreatedAt); err != nil {
			return nil, fmt.Errorf("scanning webhook: %w", err)
		}
		dec, err := auth.DecryptSecret(s.secretKey, encSecret)
		if err == nil {
			w.Secret = dec
		}
		w.HasSecret = w.Secret != ""
		list = append(list, w)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating webhooks: %w", err)
	}
	return list, nil
}

func (s *Store) CreateWebhook(ctx context.Context, projectID *string, name, url, secret string) (*domain.Webhook, error) {
	encSecret, err := auth.EncryptSecret(s.secretKey, secret)
	if err != nil {
		return nil, err
	}
	var w domain.Webhook
	err = s.pool.QueryRow(ctx, `
		INSERT INTO webhooks (project_id, name, url, secret)
		VALUES ($1::uuid, $2, $3, $4)
		RETURNING id::text, project_id::text, name, url, (secret <> '') AS has_secret, active, created_at
	`, projectID, name, url, encSecret).Scan(
		&w.ID, &w.ProjectID, &w.Name, &w.URL, &w.HasSecret, &w.Active, &w.CreatedAt,
	)
	if err != nil {
		return nil, mapErr(err)
	}
	return &w, nil
}

func (s *Store) GetWebhook(ctx context.Context, id string) (*domain.Webhook, string, error) {
	var w domain.Webhook
	var projectKey string
	err := s.pool.QueryRow(ctx, `
		SELECT w.id::text, w.project_id::text, COALESCE(p.key, ''), w.name, w.url, (w.secret <> '') AS has_secret, w.active, w.created_at
		FROM webhooks w
		LEFT JOIN projects p ON p.id = w.project_id
		WHERE w.id = $1::uuid
	`, id).Scan(
		&w.ID, &w.ProjectID, &projectKey, &w.Name, &w.URL, &w.HasSecret, &w.Active, &w.CreatedAt,
	)
	if err != nil {
		return nil, "", mapErr(err)
	}
	return &w, projectKey, nil
}

func (s *Store) UpdateWebhook(ctx context.Context, id, name, url, secret string, updateSecret bool, active *bool) (*domain.Webhook, error) {
	encSecret := ""
	if updateSecret {
		var err error
		encSecret, err = auth.EncryptSecret(s.secretKey, secret)
		if err != nil {
			return nil, err
		}
	}
	var w domain.Webhook
	err := s.pool.QueryRow(ctx, `
		UPDATE webhooks
		SET name = $2,
		    url = $3,
		    secret = CASE WHEN $4 THEN $5 ELSE secret END,
		    active = COALESCE($6, active)
		WHERE id = $1::uuid
		RETURNING id::text, project_id::text, name, url, (secret <> '') AS has_secret, active, created_at
	`, id, name, url, updateSecret, encSecret, active).Scan(
		&w.ID, &w.ProjectID, &w.Name, &w.URL, &w.HasSecret, &w.Active, &w.CreatedAt,
	)
	if err != nil {
		return nil, mapErr(err)
	}
	return &w, nil
}

func (s *Store) DeleteWebhook(ctx context.Context, id string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM webhooks WHERE id = $1::uuid`, id)
	if err != nil {
		return mapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (s *Store) RecordWebhookDelivery(ctx context.Context, webhookID, projectID, analysisID string, statusCode int, payload json.RawMessage, respBody string, success bool) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO webhook_deliveries (webhook_id, project_id, analysis_id, status_code, payload, response_body, success)
		VALUES ($1::uuid, $2::uuid, NULLIF($3, '')::uuid, $4, $5, $6, $7)
	`, webhookID, projectID, analysisID, statusCode, payload, respBody, success)
	return mapErr(err)
}

func (s *Store) ListWebhookDeliveries(ctx context.Context, webhookID string) ([]domain.WebhookDelivery, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id::text, webhook_id::text, project_id::text, analysis_id::text, status_code, payload, response_body, success, delivered_at
		FROM webhook_deliveries
		WHERE webhook_id = $1::uuid
		ORDER BY delivered_at DESC
		LIMIT 50
	`, webhookID)
	if err != nil {
		return nil, fmt.Errorf("listing webhook deliveries: %w", err)
	}
	defer rows.Close()

	list := make([]domain.WebhookDelivery, 0)
	for rows.Next() {
		var d domain.WebhookDelivery
		if err := rows.Scan(&d.ID, &d.WebhookID, &d.ProjectID, &d.AnalysisID, &d.StatusCode, &d.Payload, &d.ResponseBody, &d.Success, &d.DeliveredAt); err != nil {
			return nil, fmt.Errorf("scanning webhook delivery: %w", err)
		}
		list = append(list, d)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating deliveries: %w", err)
	}
	return list, nil
}
