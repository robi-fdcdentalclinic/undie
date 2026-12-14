package store

import (
	"context"
	"fmt"

	"github.com/undie/undie/internal/domain"
)

func (s *Store) CreateNotification(ctx context.Context, userID, kind, title, body, link string) {
	if userID == "" || title == "" {
		return
	}
	_, _ = s.pool.Exec(ctx, `
		INSERT INTO notifications (user_id, kind, title, body, link)
		VALUES ($1::uuid, $2, $3, $4, $5)
	`, userID, kind, title, body, link)
}

func (s *Store) NotifyProjectAdmins(ctx context.Context, projectID, kind, title, body, link string) {
	_, _ = s.pool.Exec(ctx, `
		INSERT INTO notifications (user_id, kind, title, body, link)
		SELECT DISTINCT u.id, $2, $3, $4, $5
		FROM users u
		WHERE u.active = TRUE
		  AND (
		    u.role = 'admin'
		    OR EXISTS (SELECT 1 FROM project_permissions pp WHERE pp.project_id = $1::uuid AND pp.user_id = u.id)
		    OR EXISTS (
		      SELECT 1 FROM project_group_permissions pgp
		      JOIN user_group_members gm ON gm.group_id = pgp.group_id
		      WHERE pgp.project_id = $1::uuid AND gm.user_id = u.id
		    )
		  )
	`, projectID, kind, title, body, link)
}

func (s *Store) ListUserNotifications(ctx context.Context, userID string) ([]domain.Notification, int, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id::text, user_id::text, kind, title, body, link, read, created_at
		FROM notifications
		WHERE user_id = $1::uuid
		ORDER BY created_at DESC
		LIMIT 50
	`, userID)
	if err != nil {
		return nil, 0, fmt.Errorf("listing notifications: %w", err)
	}
	defer rows.Close()

	list := make([]domain.Notification, 0)
	unread := 0
	for rows.Next() {
		var n domain.Notification
		if err := rows.Scan(&n.ID, &n.UserID, &n.Kind, &n.Title, &n.Body, &n.Link, &n.Read, &n.CreatedAt); err != nil {
			return nil, 0, fmt.Errorf("scanning notification: %w", err)
		}
		if !n.Read {
			unread++
		}
		list = append(list, n)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterating notifications: %w", err)
	}
	return list, unread, nil
}

func (s *Store) MarkNotificationsRead(ctx context.Context, userID, notificationID string) error {
	if notificationID == "" {
		_, err := s.pool.Exec(ctx, `UPDATE notifications SET read = TRUE WHERE user_id = $1::uuid`, userID)
		return mapErr(err)
	}
	_, err := s.pool.Exec(ctx, `UPDATE notifications SET read = TRUE WHERE id = $1::uuid AND user_id = $2::uuid`, notificationID, userID)
	return mapErr(err)
}
