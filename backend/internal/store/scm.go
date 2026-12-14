package store

import (
	"context"
	"fmt"

	"github.com/undie/undie/internal/auth"
	"github.com/undie/undie/internal/domain"
)

func (s *Store) ListSCMIntegrations(ctx context.Context, projectID string) ([]domain.SCMIntegration, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id::text, project_id::text, provider, repo_slug, api_url, (token <> '') AS has_token, active, created_at
		FROM scm_integrations
		WHERE ($1 = '' OR project_id = $1::uuid)
		ORDER BY created_at DESC
	`, projectID)
	if err != nil {
		return nil, fmt.Errorf("listing scm integrations: %w", err)
	}
	defer rows.Close()

	list := make([]domain.SCMIntegration, 0)
	for rows.Next() {
		var item domain.SCMIntegration
		if err := rows.Scan(&item.ID, &item.ProjectID, &item.Provider, &item.RepoSlug, &item.APIURL, &item.HasToken, &item.Active, &item.CreatedAt); err != nil {
			return nil, fmt.Errorf("scanning scm integration: %w", err)
		}
		list = append(list, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating scm integrations: %w", err)
	}
	return list, nil
}

func (s *Store) ListActiveSCMForProject(ctx context.Context, projectID string) ([]domain.SCMIntegration, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id::text, project_id::text, provider, repo_slug, api_url, token, active, created_at
		FROM scm_integrations
		WHERE project_id = $1::uuid AND active = TRUE
	`, projectID)
	if err != nil {
		return nil, fmt.Errorf("listing active scm integrations: %w", err)
	}
	defer rows.Close()

	list := make([]domain.SCMIntegration, 0)
	for rows.Next() {
		var item domain.SCMIntegration
		var encToken string
		if err := rows.Scan(&item.ID, &item.ProjectID, &item.Provider, &item.RepoSlug, &item.APIURL, &encToken, &item.Active, &item.CreatedAt); err != nil {
			return nil, fmt.Errorf("scanning scm integration: %w", err)
		}
		dec, err := auth.DecryptSecret(s.secretKey, encToken)
		if err == nil {
			item.Token = dec
		}
		item.HasToken = item.Token != ""
		list = append(list, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating scm integrations: %w", err)
	}
	return list, nil
}

func (s *Store) UpsertSCMIntegration(ctx context.Context, projectID, provider, repoSlug, apiURL, token string) (*domain.SCMIntegration, error) {
	encToken, err := auth.EncryptSecret(s.secretKey, token)
	if err != nil {
		return nil, err
	}
	var item domain.SCMIntegration
	err = s.pool.QueryRow(ctx, `
		INSERT INTO scm_integrations (project_id, provider, repo_slug, api_url, token)
		VALUES ($1::uuid, $2, $3, $4, $5)
		ON CONFLICT (project_id, provider) DO UPDATE SET
			repo_slug = EXCLUDED.repo_slug,
			api_url = EXCLUDED.api_url,
			token = CASE WHEN EXCLUDED.token <> '' THEN EXCLUDED.token ELSE scm_integrations.token END,
			active = TRUE
		RETURNING id::text, project_id::text, provider, repo_slug, api_url, (token <> '') AS has_token, active, created_at
	`, projectID, provider, repoSlug, apiURL, encToken).Scan(
		&item.ID, &item.ProjectID, &item.Provider, &item.RepoSlug, &item.APIURL, &item.HasToken, &item.Active, &item.CreatedAt,
	)
	if err != nil {
		return nil, mapErr(err)
	}
	return &item, nil
}

func (s *Store) DeleteSCMIntegration(ctx context.Context, id string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM scm_integrations WHERE id = $1::uuid`, id)
	if err != nil {
		return mapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}
