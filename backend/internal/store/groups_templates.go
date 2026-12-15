package store

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/undie/undie/internal/domain"
)

func (s *Store) ListGroups(ctx context.Context, query string) ([]domain.UserGroup, error) {
	rows, err := s.reader().Query(ctx, `
		SELECT id::text, name, description, created_at
		FROM user_groups
		WHERE ($1 = '' OR name ILIKE '%' || $1 || '%' ESCAPE '\' OR description ILIKE '%' || $1 || '%' ESCAPE '\')
		ORDER BY name ASC
	`, escapeLike(query))
	if err != nil {
		return nil, fmt.Errorf("listing groups: %w", err)
	}
	defer rows.Close()

	groups := make([]domain.UserGroup, 0)
	byID := make(map[string]int)
	for rows.Next() {
		var g domain.UserGroup
		if err := rows.Scan(&g.ID, &g.Name, &g.Description, &g.CreatedAt); err != nil {
			return nil, fmt.Errorf("scanning group: %w", err)
		}
		g.Members = []string{}
		byID[g.ID] = len(groups)
		groups = append(groups, g)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating groups: %w", err)
	}

	mRows, err := s.pool.Query(ctx, `
		SELECT gm.group_id::text, u.login
		FROM user_group_members gm
		JOIN users u ON u.id = gm.user_id
		ORDER BY u.login ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("listing group members: %w", err)
	}
	defer mRows.Close()

	for mRows.Next() {
		var gid, login string
		if err := mRows.Scan(&gid, &login); err != nil {
			return nil, fmt.Errorf("scanning group member: %w", err)
		}
		if idx, ok := byID[gid]; ok {
			groups[idx].Members = append(groups[idx].Members, login)
		}
	}
	if err := mRows.Err(); err != nil {
		return nil, fmt.Errorf("iterating group members: %w", err)
	}
	return groups, nil
}

func (s *Store) CreateGroup(ctx context.Context, name, description string) (*domain.UserGroup, error) {
	var g domain.UserGroup
	err := s.pool.QueryRow(ctx, `
		INSERT INTO user_groups (name, description)
		VALUES ($1, $2)
		RETURNING id::text, name, description, created_at
	`, name, description).Scan(&g.ID, &g.Name, &g.Description, &g.CreatedAt)
	if err != nil {
		return nil, mapErr(err)
	}
	g.Members = []string{}
	return &g, nil
}

// SyncUserGroupsByName ensures IdP-reported groups exist and adds the user to each.
func (s *Store) SyncUserGroupsByName(ctx context.Context, userID string, groupNames []string) error {
	for _, raw := range groupNames {
		name := strings.TrimSpace(raw)
		if name == "" {
			continue
		}
		var gid string
		err := s.pool.QueryRow(ctx, `
			INSERT INTO user_groups (name, description)
			VALUES ($1, 'Synced from SSO')
			ON CONFLICT (name) DO UPDATE SET name = EXCLUDED.name
			RETURNING id::text
		`, name).Scan(&gid)
		if err != nil {
			return mapErr(err)
		}
		if _, err := s.pool.Exec(ctx, `
			INSERT INTO user_group_members (group_id, user_id)
			VALUES ($1::uuid, $2::uuid)
			ON CONFLICT DO NOTHING
		`, gid, userID); err != nil {
			return mapErr(err)
		}
	}
	return nil
}

func (s *Store) DeleteGroup(ctx context.Context, name string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM user_groups WHERE name = $1`, name)
	if err != nil {
		return mapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (s *Store) AddGroupMember(ctx context.Context, groupName, userLogin string) error {
	var gid, uid string
	if err := s.pool.QueryRow(ctx, `SELECT id::text FROM user_groups WHERE name = $1`, groupName).Scan(&gid); err != nil {
		return mapErr(err)
	}
	if err := s.pool.QueryRow(ctx, `SELECT id::text FROM users WHERE login = $1`, userLogin).Scan(&uid); err != nil {
		return mapErr(err)
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO user_group_members (group_id, user_id) VALUES ($1::uuid, $2::uuid)
		ON CONFLICT DO NOTHING
	`, gid, uid)
	return mapErr(err)
}

func (s *Store) RemoveGroupMember(ctx context.Context, groupName, userLogin string) error {
	_, err := s.pool.Exec(ctx, `
		DELETE FROM user_group_members gm
		USING user_groups g, users u
		WHERE gm.group_id = g.id AND gm.user_id = u.id
		  AND g.name = $1 AND u.login = $2
	`, groupName, userLogin)
	return mapErr(err)
}

func (s *Store) AddProjectGroupPermission(ctx context.Context, projectKey, groupName, permission string) error {
	if !ValidProjectPermissions[permission] {
		return fmt.Errorf("%w: invalid permission %q", domain.ErrInvalidInput, permission)
	}
	proj, err := s.GetProjectByKey(ctx, projectKey)
	if err != nil {
		return err
	}
	var gid string
	if err := s.pool.QueryRow(ctx, `SELECT id::text FROM user_groups WHERE name = $1`, groupName).Scan(&gid); err != nil {
		return mapErr(err)
	}
	_, err = s.pool.Exec(ctx, `
		INSERT INTO project_group_permissions (project_id, group_id, permission)
		VALUES ($1::uuid, $2::uuid, $3)
		ON CONFLICT DO NOTHING
	`, proj.ID, gid, permission)
	return mapErr(err)
}

func (s *Store) RemoveProjectGroupPermission(ctx context.Context, projectKey, groupName, permission string) error {
	_, err := s.pool.Exec(ctx, `
		DELETE FROM project_group_permissions pgp
		USING projects p, user_groups g
		WHERE pgp.project_id = p.id AND pgp.group_id = g.id
		  AND p.key = $1 AND g.name = $2 AND pgp.permission = $3
	`, projectKey, groupName, permission)
	return mapErr(err)
}

func (s *Store) ListProjectGroupPermissions(ctx context.Context, projectKey string) ([]domain.ProjectGroupPermission, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT pgp.project_id::text, pgp.group_id::text, g.name, pgp.permission
		FROM project_group_permissions pgp
		JOIN projects p ON p.id = pgp.project_id
		JOIN user_groups g ON g.id = pgp.group_id
		WHERE p.key = $1
		ORDER BY g.name ASC, pgp.permission ASC
	`, projectKey)
	if err != nil {
		return nil, fmt.Errorf("listing project group permissions: %w", err)
	}
	defer rows.Close()

	list := make([]domain.ProjectGroupPermission, 0)
	for rows.Next() {
		var item domain.ProjectGroupPermission
		if err := rows.Scan(&item.ProjectID, &item.GroupID, &item.GroupName, &item.Permission); err != nil {
			return nil, fmt.Errorf("scanning project group permission: %w", err)
		}
		list = append(list, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating project group permissions: %w", err)
	}
	return list, nil
}

func (s *Store) ListPermissionTemplates(ctx context.Context) ([]domain.PermissionTemplate, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id::text, name, project_key_pattern, description, created_at
		FROM permission_templates
		ORDER BY name ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("listing permission templates: %w", err)
	}
	defer rows.Close()

	list := make([]domain.PermissionTemplate, 0)
	byID := make(map[string]int)
	for rows.Next() {
		var t domain.PermissionTemplate
		if err := rows.Scan(&t.ID, &t.Name, &t.ProjectKeyPattern, &t.Description, &t.CreatedAt); err != nil {
			return nil, fmt.Errorf("scanning template: %w", err)
		}
		t.Entries = []domain.PermissionTemplateEntry{}
		byID[t.ID] = len(list)
		list = append(list, t)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating templates: %w", err)
	}

	eRows, err := s.pool.Query(ctx, `
		SELECT id::text, template_id::text, target_type, target_name, permission
		FROM permission_template_entries
		ORDER BY target_type ASC, target_name ASC, permission ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("listing template entries: %w", err)
	}
	defer eRows.Close()

	for eRows.Next() {
		var e domain.PermissionTemplateEntry
		if err := eRows.Scan(&e.ID, &e.TemplateID, &e.TargetType, &e.TargetName, &e.Permission); err != nil {
			return nil, fmt.Errorf("scanning template entry: %w", err)
		}
		if idx, ok := byID[e.TemplateID]; ok {
			list[idx].Entries = append(list[idx].Entries, e)
		}
	}
	if err := eRows.Err(); err != nil {
		return nil, fmt.Errorf("iterating template entries: %w", err)
	}
	return list, nil
}

func (s *Store) CreatePermissionTemplate(ctx context.Context, name, pattern, description string) (*domain.PermissionTemplate, error) {
	if pattern == "" {
		pattern = ".*"
	}
	if _, err := regexp.Compile(pattern); err != nil {
		return nil, fmt.Errorf("%w: invalid projectKeyPattern regex: %v", domain.ErrInvalidInput, err)
	}
	var t domain.PermissionTemplate
	err := s.pool.QueryRow(ctx, `
		INSERT INTO permission_templates (name, project_key_pattern, description)
		VALUES ($1, $2, $3)
		RETURNING id::text, name, project_key_pattern, description, created_at
	`, name, pattern, description).Scan(&t.ID, &t.Name, &t.ProjectKeyPattern, &t.Description, &t.CreatedAt)
	if err != nil {
		return nil, mapErr(err)
	}
	t.Entries = []domain.PermissionTemplateEntry{}
	return &t, nil
}

func (s *Store) DeletePermissionTemplate(ctx context.Context, name string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM permission_templates WHERE name = $1`, name)
	if err != nil {
		return mapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (s *Store) AddTemplateEntry(ctx context.Context, templateName, targetType, targetName, permission string) error {
	if (targetType != "user" && targetType != "group") || !ValidProjectPermissions[permission] {
		return fmt.Errorf("%w: invalid template entry", domain.ErrInvalidInput)
	}
	var tid string
	if err := s.pool.QueryRow(ctx, `SELECT id::text FROM permission_templates WHERE name = $1`, templateName).Scan(&tid); err != nil {
		return mapErr(err)
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO permission_template_entries (template_id, target_type, target_name, permission)
		VALUES ($1::uuid, $2, $3, $4)
		ON CONFLICT DO NOTHING
	`, tid, targetType, targetName, permission)
	return mapErr(err)
}

func (s *Store) DeleteTemplateEntry(ctx context.Context, entryID string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM permission_template_entries WHERE id = $1::uuid`, entryID)
	if err != nil {
		return mapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// ApplyMatchingTemplatesToProject applies every template whose project_key_pattern matches projectKey.
func (s *Store) ApplyMatchingTemplatesToProject(ctx context.Context, projectKey string) error {
	templates, err := s.ListPermissionTemplates(ctx)
	if err != nil {
		return err
	}
	for _, tpl := range templates {
		re, err := regexp.Compile(tpl.ProjectKeyPattern)
		if err != nil || !re.MatchString(projectKey) {
			continue
		}
		for _, entry := range tpl.Entries {
			if entry.TargetType == "user" {
				_ = s.AddProjectPermission(ctx, projectKey, entry.TargetName, entry.Permission)
			} else {
				_ = s.AddProjectGroupPermission(ctx, projectKey, entry.TargetName, entry.Permission)
			}
		}
	}
	return nil
}
