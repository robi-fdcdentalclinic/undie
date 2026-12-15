package store

import (
	"context"
	"fmt"
	"time"

	"github.com/undie/undie/internal/domain"
)

func (s *Store) CreateUser(ctx context.Context, login, name, email, passwordHash, role string) (*domain.User, error) {
	if role == "" {
		role = "user"
	}
	var u domain.User
	err := s.pool.QueryRow(ctx, `
		INSERT INTO users (login, name, email, password_hash, role)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id::text, login, name, email, password_hash, role, active, created_at
	`, login, name, email, passwordHash, role).Scan(
		&u.ID, &u.Login, &u.Name, &u.Email, &u.PasswordHash, &u.Role, &u.Active, &u.CreatedAt,
	)
	if err != nil {
		return nil, mapErr(err)
	}
	return &u, nil
}

func (s *Store) GetUserByLogin(ctx context.Context, login string) (*domain.User, error) {
	var u domain.User
	err := s.pool.QueryRow(ctx, `
		SELECT id::text, login, name, email, password_hash, role, auth_provider, active, created_at
		FROM users
		WHERE login = $1
	`, login).Scan(
		&u.ID, &u.Login, &u.Name, &u.Email, &u.PasswordHash, &u.Role, &u.AuthProvider, &u.Active, &u.CreatedAt,
	)
	if err != nil {
		return nil, mapErr(err)
	}
	return &u, nil
}

func (s *Store) GetUserByID(ctx context.Context, id string) (*domain.User, error) {
	var u domain.User
	err := s.pool.QueryRow(ctx, `
		SELECT id::text, login, name, email, password_hash, role, auth_provider, active, created_at
		FROM users
		WHERE id = $1::uuid
	`, id).Scan(
		&u.ID, &u.Login, &u.Name, &u.Email, &u.PasswordHash, &u.Role, &u.AuthProvider, &u.Active, &u.CreatedAt,
	)
	if err != nil {
		return nil, mapErr(err)
	}
	return &u, nil
}

func (s *Store) ListUsers(ctx context.Context, query string) ([]domain.User, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id::text, login, name, email, role, auth_provider, active, created_at
		FROM users
		WHERE ($1 = '' OR login ILIKE '%' || $1 || '%' ESCAPE '\' OR name ILIKE '%' || $1 || '%' ESCAPE '\')
		ORDER BY created_at ASC
	`, escapeLike(query))
	if err != nil {
		return nil, fmt.Errorf("listing users: %w", err)
	}
	defer rows.Close()

	users := make([]domain.User, 0)
	for rows.Next() {
		var u domain.User
		if err := rows.Scan(&u.ID, &u.Login, &u.Name, &u.Email, &u.Role, &u.AuthProvider, &u.Active, &u.CreatedAt); err != nil {
			return nil, fmt.Errorf("scanning user: %w", err)
		}
		users = append(users, u)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating users: %w", err)
	}
	return users, nil
}

func (s *Store) CreateUserToken(ctx context.Context, userID, name, tokenHash, prefix string, expiresAt *time.Time) (*domain.UserToken, error) {
	var t domain.UserToken
	err := s.pool.QueryRow(ctx, `
		INSERT INTO user_tokens (user_id, name, token_hash, token_prefix, expires_at)
		VALUES ($1::uuid, $2, $3, $4, $5)
		RETURNING id::text, user_id::text, name, token_prefix, expires_at, last_used_at, created_at
	`, userID, name, tokenHash, prefix, expiresAt).Scan(
		&t.ID, &t.UserID, &t.Name, &t.TokenPrefix, &t.ExpiresAt, &t.LastUsedAt, &t.CreatedAt,
	)
	if err != nil {
		return nil, mapErr(err)
	}
	return &t, nil
}

func (s *Store) ListUserTokens(ctx context.Context, userID string) ([]domain.UserToken, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id::text, user_id::text, name, token_prefix, expires_at, last_used_at, created_at
		FROM user_tokens
		WHERE user_id = $1::uuid
		ORDER BY created_at DESC
	`, userID)
	if err != nil {
		return nil, fmt.Errorf("listing user tokens: %w", err)
	}
	defer rows.Close()

	tokens := make([]domain.UserToken, 0)
	for rows.Next() {
		var t domain.UserToken
		if err := rows.Scan(&t.ID, &t.UserID, &t.Name, &t.TokenPrefix, &t.ExpiresAt, &t.LastUsedAt, &t.CreatedAt); err != nil {
			return nil, fmt.Errorf("scanning token: %w", err)
		}
		tokens = append(tokens, t)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating tokens: %w", err)
	}
	return tokens, nil
}

func (s *Store) RevokeUserToken(ctx context.Context, userID, name string) error {
	tag, err := s.pool.Exec(ctx, `
		DELETE FROM user_tokens
		WHERE user_id = $1::uuid AND name = $2
	`, userID, name)
	if err != nil {
		return mapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (s *Store) AuthenticateAPIToken(ctx context.Context, tokenHash string) (*domain.User, error) {
	var u domain.User
	var tokenID string
	err := s.pool.QueryRow(ctx, `
		SELECT u.id::text, u.login, u.name, u.email, u.role, u.active, u.created_at, t.id::text
		FROM user_tokens t
		JOIN users u ON u.id = t.user_id
		WHERE t.token_hash = $1
		  AND u.active = TRUE
		  AND (t.expires_at IS NULL OR t.expires_at > NOW())
	`, tokenHash).Scan(
		&u.ID, &u.Login, &u.Name, &u.Email, &u.Role, &u.Active, &u.CreatedAt, &tokenID,
	)
	if err != nil {
		return nil, mapErr(err)
	}
	_, _ = s.pool.Exec(ctx, `UPDATE user_tokens SET last_used_at = NOW() WHERE id = $1::uuid`, tokenID)
	return &u, nil
}

func (s *Store) UpdateUserPassword(ctx context.Context, userID, passwordHash string) error {
	tag, err := s.pool.Exec(ctx, `UPDATE users SET password_hash = $2 WHERE id = $1::uuid`, userID, passwordHash)
	if err != nil {
		return mapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}
