package repositories

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/cermuel/outpost/codes"
	"github.com/cermuel/outpost/dto"
	"github.com/jackc/pgx/v5"
)

// FindMail loads a notification with its recipient. Returns
// ErrNotificationNotFound if the user has since left the workspace.
func (r *NotificationRepository) FindMail(parent context.Context, id uuid.UUID) (dto.NotificationMail, error) {
	ctx, cancel := context.WithTimeout(parent, 5*time.Second)
	defer cancel()

	rows, _ := r.pool.Query(ctx, `
		SELECT n.user_id, n.workspace_id, n.form_id, n.event, n.title, n.body, n.link, n.emailed_at, u.email, w.name AS workspace_name
		FROM notifications n
		JOIN users u ON u.id = n.user_id
		JOIN workspaces w ON w.id = n.workspace_id
		JOIN workspace_members wm ON wm.user_id = n.user_id AND wm.workspace_id = n.workspace_id
		WHERE n.id = $1`, id)

	m, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[dto.NotificationMail])
	if errors.Is(err, pgx.ErrNoRows) {
		return dto.NotificationMail{}, codes.ErrNotificationNotFound
	}
	if err != nil {
		return dto.NotificationMail{}, fmt.Errorf("Error finding notification mail: %w", err)
	}
	return m, nil
}

func (r *NotificationRepository) MarkEmailed(parent context.Context, id uuid.UUID) error {
	ctx, cancel := context.WithTimeout(parent, 5*time.Second)
	defer cancel()

	if _, err := r.pool.Exec(ctx, `UPDATE notifications SET emailed_at = now() WHERE id = $1`, id); err != nil {
		return fmt.Errorf("Error marking notification emailed: %w", err)
	}
	return nil
}

func (r *NotificationRepository) DigestRecipients(parent context.Context) ([]dto.DigestRecipient, error) {
	ctx, cancel := context.WithTimeout(parent, 30*time.Second)
	defer cancel()

	rows, _ := r.pool.Query(ctx, `SELECT DISTINCT user_id, workspace_id FROM notifications WHERE digest_pending`)
	recipients, err := pgx.CollectRows(rows, pgx.RowToStructByName[dto.DigestRecipient])
	if err != nil {
		return nil, fmt.Errorf("Error getting digest recipients: %w", err)
	}
	return recipients, nil
}

// Digest returns what a user has pending up to before. It first drops anything
// they have since turned off, and everything if they left the workspace.
func (r *NotificationRepository) Digest(parent context.Context, to dto.DigestRecipient, before time.Time) (dto.Digest, error) {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()

	// These rows were saved as daily, so that is the fallback here.
	email := frequencySQL("n.user_id", "n.workspace_id", "n.form_id", "n.event", "'email'", "'daily'")
	_, err := r.pool.Exec(ctx, `UPDATE notifications n SET digest_pending = false
		WHERE n.user_id = $1 AND n.workspace_id = $2 AND n.digest_pending
		AND (`+email+` = 'off' OR NOT EXISTS (
			SELECT 1 FROM workspace_members wm WHERE wm.user_id = n.user_id AND wm.workspace_id = n.workspace_id
		))`, to.UserID, to.WorkspaceID)
	if err != nil {
		return dto.Digest{}, fmt.Errorf("Error dropping unwanted digest items: %w", err)
	}

	rows, _ := r.pool.Query(ctx, `SELECT title, link, COUNT(*) AS count FROM notifications
		WHERE user_id = $1 AND workspace_id = $2 AND digest_pending AND created_at <= $3
		GROUP BY title, link
		ORDER BY MAX(created_at) DESC, title`, to.UserID, to.WorkspaceID, before)
	items, err := pgx.CollectRows(rows, pgx.RowToStructByName[dto.DigestItem])
	if err != nil {
		return dto.Digest{}, fmt.Errorf("Error getting digest items: %w", err)
	}
	if len(items) == 0 {
		return dto.Digest{}, nil
	}

	digest := dto.Digest{Items: items}
	err = r.pool.QueryRow(ctx, `SELECT u.email, w.name FROM users u, workspaces w WHERE u.id = $1 AND w.id = $2`,
		to.UserID, to.WorkspaceID).Scan(&digest.Email, &digest.WorkspaceName)
	if err != nil {
		return dto.Digest{}, fmt.Errorf("Error getting digest recipient: %w", err)
	}
	return digest, nil
}

func (r *NotificationRepository) MarkDigested(parent context.Context, to dto.DigestRecipient, before time.Time) error {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()

	_, err := r.pool.Exec(ctx, `UPDATE notifications SET digest_pending = false, emailed_at = now()
		WHERE user_id = $1 AND workspace_id = $2 AND digest_pending AND created_at <= $3`, to.UserID, to.WorkspaceID, before)
	if err != nil {
		return fmt.Errorf("Error marking digest sent: %w", err)
	}
	return nil
}
