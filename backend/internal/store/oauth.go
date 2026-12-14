package store

import (
	"context"
	"fmt"

	"github.com/undie/undie/internal/auth"
	"github.com/undie/undie/internal/domain"
)

func (s *Store) ListOAuthProviders(ctx context.Context, onlyEnabled bool) ([]domain.OAuthProvider, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id::text, name, display_name, provider_type, auth_url, token_url, userinfo_url,
		       client_id, (client_secret <> '') AS has_secret, scopes,
		       login_field, name_field, email_field, role_field, admin_role_value, groups_field,
		       use_pkce, enabled, created_at
		FROM oauth_providers
		WHERE ($1 = FALSE OR enabled = TRUE)
		ORDER BY display_name ASC
	`, onlyEnabled)
	if err != nil {
		return nil, fmt.Errorf("listing oauth providers: %w", err)
	}
	defer rows.Close()

	list := make([]domain.OAuthProvider, 0)
	for rows.Next() {
		var p domain.OAuthProvider
		if err := rows.Scan(
			&p.ID, &p.Name, &p.DisplayName, &p.ProviderType, &p.AuthURL, &p.TokenURL, &p.UserinfoURL,
			&p.ClientID, &p.HasSecret, &p.Scopes,
			&p.LoginField, &p.NameField, &p.EmailField, &p.RoleField, &p.AdminRoleValue, &p.GroupsField,
			&p.UsePKCE, &p.Enabled, &p.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scanning oauth provider: %w", err)
		}
		list = append(list, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating oauth providers: %w", err)
	}
	return list, nil
}

func (s *Store) GetOAuthProviderWithSecret(ctx context.Context, name string) (*domain.OAuthProvider, error) {
	var p domain.OAuthProvider
	var encSecret string
	err := s.pool.QueryRow(ctx, `
		SELECT id::text, name, display_name, provider_type, auth_url, token_url, userinfo_url,
		       client_id, client_secret, scopes,
		       login_field, name_field, email_field, role_field, admin_role_value, groups_field,
		       use_pkce, enabled, created_at
		FROM oauth_providers
		WHERE name = $1
	`, name).Scan(
		&p.ID, &p.Name, &p.DisplayName, &p.ProviderType, &p.AuthURL, &p.TokenURL, &p.UserinfoURL,
		&p.ClientID, &encSecret, &p.Scopes,
		&p.LoginField, &p.NameField, &p.EmailField, &p.RoleField, &p.AdminRoleValue, &p.GroupsField,
		&p.UsePKCE, &p.Enabled, &p.CreatedAt,
	)
	if err != nil {
		return nil, mapErr(err)
	}
	dec, err := auth.DecryptSecret(s.secretKey, encSecret)
	if err != nil {
		return nil, err
	}
	p.ClientSecret = dec
	p.HasSecret = dec != ""
	return &p, nil
}

func (s *Store) UpsertOAuthProvider(ctx context.Context, in domain.OAuthProvider) (*domain.OAuthProvider, error) {
	encSecret, err := auth.EncryptSecret(s.secretKey, in.ClientSecret)
	if err != nil {
		return nil, err
	}
	var p domain.OAuthProvider
	err = s.pool.QueryRow(ctx, `
		INSERT INTO oauth_providers (
			name, display_name, provider_type, auth_url, token_url, userinfo_url,
			client_id, client_secret, scopes,
			login_field, name_field, email_field, role_field, admin_role_value, groups_field,
			use_pkce, enabled
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17)
		ON CONFLICT (name) DO UPDATE SET
			display_name = EXCLUDED.display_name,
			provider_type = EXCLUDED.provider_type,
			auth_url = EXCLUDED.auth_url,
			token_url = EXCLUDED.token_url,
			userinfo_url = EXCLUDED.userinfo_url,
			client_id = EXCLUDED.client_id,
			client_secret = CASE WHEN EXCLUDED.client_secret <> '' THEN EXCLUDED.client_secret ELSE oauth_providers.client_secret END,
			scopes = EXCLUDED.scopes,
			login_field = EXCLUDED.login_field,
			name_field = EXCLUDED.name_field,
			email_field = EXCLUDED.email_field,
			role_field = EXCLUDED.role_field,
			admin_role_value = EXCLUDED.admin_role_value,
			groups_field = EXCLUDED.groups_field,
			use_pkce = EXCLUDED.use_pkce,
			enabled = EXCLUDED.enabled
		RETURNING id::text, name, display_name, provider_type, auth_url, token_url, userinfo_url,
		          client_id, (client_secret <> '') AS has_secret, scopes,
		          login_field, name_field, email_field, role_field, admin_role_value, groups_field,
		          use_pkce, enabled, created_at
	`, in.Name, in.DisplayName, in.ProviderType, in.AuthURL, in.TokenURL, in.UserinfoURL,
		in.ClientID, encSecret, in.Scopes,
		in.LoginField, in.NameField, in.EmailField, in.RoleField, in.AdminRoleValue, in.GroupsField,
		in.UsePKCE, in.Enabled).Scan(
		&p.ID, &p.Name, &p.DisplayName, &p.ProviderType, &p.AuthURL, &p.TokenURL, &p.UserinfoURL,
		&p.ClientID, &p.HasSecret, &p.Scopes,
		&p.LoginField, &p.NameField, &p.EmailField, &p.RoleField, &p.AdminRoleValue, &p.GroupsField,
		&p.UsePKCE, &p.Enabled, &p.CreatedAt,
	)
	if err != nil {
		return nil, mapErr(err)
	}
	return &p, nil
}

func (s *Store) DeleteOAuthProvider(ctx context.Context, name string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM oauth_providers WHERE name = $1`, name)
	if err != nil {
		return mapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// UpsertOAuthUser finds or provisions a user authenticated via an external OAuth2 provider.
func (s *Store) UpsertOAuthUser(ctx context.Context, providerName, subject, login, name, email, role string) (*domain.User, error) {
	if role != "admin" {
		role = "user"
	}
	if name == "" {
		name = login
	}

	var u domain.User
	err := s.pool.QueryRow(ctx, `
		INSERT INTO users (login, name, email, password_hash, role, auth_provider, external_subject)
		VALUES ($1, $2, $3, '', $4, $5, $6)
		ON CONFLICT (login) DO UPDATE SET
			name = COALESCE(NULLIF(EXCLUDED.name, ''), users.name),
			email = COALESCE(NULLIF(EXCLUDED.email, ''), users.email),
			auth_provider = CASE WHEN users.auth_provider = 'local' THEN users.auth_provider ELSE EXCLUDED.auth_provider END,
			external_subject = CASE WHEN users.external_subject = '' THEN EXCLUDED.external_subject ELSE users.external_subject END
		RETURNING id::text, login, name, email, role, auth_provider, active, created_at
	`, login, name, email, role, providerName, subject).Scan(
		&u.ID, &u.Login, &u.Name, &u.Email, &u.Role, &u.AuthProvider, &u.Active, &u.CreatedAt,
	)
	if err != nil {
		return nil, mapErr(err)
	}
	return &u, nil
}
