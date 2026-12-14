package store

import (
	"context"
	"fmt"

	"github.com/undie/undie/internal/domain"
)

// ValidProjectPermissions lists allowed per-project RBAC roles.
var ValidProjectPermissions = map[string]bool{
	"browse":     true,
	"scan":       true,
	"issueadmin": true,
	"admin":      true,
}

func (s *Store) UpdateProjectVisibility(ctx context.Context, projectKey, visibility string) error {
	if visibility != "public" && visibility != "private" {
		return fmt.Errorf("%w: visibility must be public or private", domain.ErrInvalidInput)
	}
	tag, err := s.pool.Exec(ctx, `
		UPDATE projects SET visibility = $2, updated_at = NOW() WHERE key = $1
	`, projectKey, visibility)
	if err != nil {
		return mapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (s *Store) AddProjectPermission(ctx context.Context, projectKey, userLogin, permission string) error {
	if !ValidProjectPermissions[permission] {
		return fmt.Errorf("%w: invalid permission %q", domain.ErrInvalidInput, permission)
	}
	proj, err := s.GetProjectByKey(ctx, projectKey)
	if err != nil {
		return err
	}
	u, err := s.GetUserByLogin(ctx, userLogin)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `
		INSERT INTO project_permissions (project_id, user_id, permission)
		VALUES ($1::uuid, $2::uuid, $3)
		ON CONFLICT DO NOTHING
	`, proj.ID, u.ID, permission)
	return mapErr(err)
}

func (s *Store) RemoveProjectPermission(ctx context.Context, projectKey, userLogin, permission string) error {
	proj, err := s.GetProjectByKey(ctx, projectKey)
	if err != nil {
		return err
	}
	u, err := s.GetUserByLogin(ctx, userLogin)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `
		DELETE FROM project_permissions
		WHERE project_id = $1::uuid AND user_id = $2::uuid AND permission = $3
	`, proj.ID, u.ID, permission)
	return mapErr(err)
}

func (s *Store) ListProjectPermissions(ctx context.Context, projectKey string) ([]domain.ProjectPermission, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT pp.project_id::text, pp.user_id::text, u.login, u.name, pp.permission
		FROM project_permissions pp
		JOIN projects p ON p.id = pp.project_id
		JOIN users u ON u.id = pp.user_id
		WHERE p.key = $1
		ORDER BY u.login ASC, pp.permission ASC
	`, projectKey)
	if err != nil {
		return nil, fmt.Errorf("listing project permissions: %w", err)
	}
	defer rows.Close()

	out := make([]domain.ProjectPermission, 0)
	for rows.Next() {
		var item domain.ProjectPermission
		if err := rows.Scan(&item.ProjectID, &item.UserID, &item.UserLogin, &item.UserName, &item.Permission); err != nil {
			return nil, fmt.Errorf("scanning project permission: %w", err)
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating project permissions: %w", err)
	}
	return out, nil
}

// CanAccessProject checks whether a user (nil = anonymous) holds the required permission on a project.
// Global admins always pass; public projects allow "browse" to anyone.
func (s *Store) CanAccessProject(ctx context.Context, user *domain.User, projectKey, requiredPerm string) (bool, error) {
	var projID, visibility string
	err := s.pool.QueryRow(ctx, `
		SELECT id::text, visibility FROM projects WHERE key = $1
	`, projectKey).Scan(&projID, &visibility)
	if err != nil {
		return false, mapErr(err)
	}

	if user != nil && user.Role == "admin" {
		return true, nil
	}
	if visibility == "public" && requiredPerm == "browse" {
		return true, nil
	}
	if user == nil {
		return false, nil
	}

	var allowed bool
	err = s.pool.QueryRow(ctx, `
		SELECT (
			EXISTS (
				SELECT 1 FROM project_permissions
				WHERE project_id = $1::uuid
				  AND user_id = $2::uuid
				  AND (
				    permission = 'admin'
				    OR permission = $3
				    OR ($3 = 'browse' AND permission IN ('scan', 'issueadmin'))
				  )
			)
			OR EXISTS (
				SELECT 1 FROM project_group_permissions pgp
				JOIN user_group_members gm ON gm.group_id = pgp.group_id
				WHERE pgp.project_id = $1::uuid
				  AND gm.user_id = $2::uuid
				  AND (
				    pgp.permission = 'admin'
				    OR pgp.permission = $3
				    OR ($3 = 'browse' AND pgp.permission IN ('scan', 'issueadmin'))
				  )
			)
		)
	`, projID, user.ID, requiredPerm).Scan(&allowed)
	if err != nil {
		return false, mapErr(err)
	}
	return allowed, nil
}
