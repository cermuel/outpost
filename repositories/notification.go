package repositories

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/cermuel/outpost/codes"
	"github.com/cermuel/outpost/dto"
	"github.com/cermuel/outpost/model"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/sync/errgroup"
)

type NotificationRepository struct {
	pool *pgxpool.Pool
}

func NewNotificationRepository(pool *pgxpool.Pool) *NotificationRepository {
	return &NotificationRepository{pool: pool}
}

// Send saves a notification for every workspace member who wants it.
// enqueueMails gets the ids that need an instant email and runs in the same
// transaction, so the rows and their mail jobs are saved together.
// It returns the in-app notifications once they are committed.
func (r *NotificationRepository) Send(parent context.Context, p dto.NotificationPayload, enqueueMails func(ctx context.Context, tx pgx.Tx, ids []uuid.UUID) error) ([]model.Notification, error) {
	ctx, cancel := context.WithTimeout(parent, 15*time.Second)
	defer cancel()

	data := json.RawMessage(`{}`)
	if p.Data != nil {
		raw, err := json.Marshal(p.Data)
		if err != nil {
			return nil, fmt.Errorf("Error encoding notification data: %w", err)
		}
		data = raw
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	inApp := frequencySQL("wm.user_id", "wm.workspace_id", "$2::uuid", "$3::notification_event", "'in_app'", "$8::notification_frequency")
	email := frequencySQL("wm.user_id", "wm.workspace_id", "$2::uuid", "$3::notification_event", "'email'", "$9::notification_frequency")

	rows, _ := tx.Query(ctx, `
		WITH recipients AS (
			SELECT wm.user_id, `+inApp+` AS in_app, `+email+` AS email
			FROM workspace_members wm
			WHERE wm.workspace_id = $1 AND (wm.role <> 'viewer' OR $10::bool)
		), inserted AS (
			INSERT INTO notifications (user_id, workspace_id, form_id, event, title, body, link, data, in_app, digest_pending)
			SELECT user_id, $1, $2::uuid, $3::notification_event, $4, $5, NULLIF($6::text, ''), $7::jsonb, in_app <> 'off', email = 'daily'
			FROM recipients
			WHERE in_app <> 'off' OR email <> 'off'
			RETURNING *
		)
		SELECT i.*, rc.email = 'instant' AS email_now FROM inserted i JOIN recipients rc ON rc.user_id = i.user_id`,
		p.WorkspaceID, p.FormID, p.Event, p.Title, p.Body, p.Link, data,
		model.DefaultFrequency(p.Event, model.InApp), model.DefaultFrequency(p.Event, model.Email), p.Event.VisibleToViewers())

	sent, err := pgx.CollectRows(rows, pgx.RowToStructByName[dto.SentNotification])
	if err != nil {
		return nil, fmt.Errorf("Error saving notifications: %w", err)
	}

	var ids []uuid.UUID
	var inAppNotifications []model.Notification
	for _, s := range sent {
		if s.EmailNow {
			ids = append(ids, s.ID)
		}
		if s.InApp {
			inAppNotifications = append(inAppNotifications, s.Notification)
		}
	}

	if len(ids) > 0 {
		if err := enqueueMails(ctx, tx, ids); err != nil {
			return nil, fmt.Errorf("Error queueing notification mails: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("Error committing notifications: %w", err)
	}
	return inAppNotifications, nil
}

func (r *NotificationRepository) List(parent context.Context, userId, workspaceId uuid.UUID, params dto.NotificationListPayload) (dto.PaginationResponse[model.Notification], error) {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()

	const where = ` FROM notifications
		WHERE user_id = $1 AND workspace_id = $2 AND in_app AND (NOT $3::bool OR read_at IS NULL)`

	var notifications []model.Notification
	var total int64
	grp, gctx := errgroup.WithContext(ctx)

	grp.Go(func() error {
		rows, _ := r.pool.Query(gctx, `SELECT *`+where+` ORDER BY created_at DESC, id LIMIT $4 OFFSET $5`,
			userId, workspaceId, params.Unread, params.Limit, (params.Page-1)*params.Limit)
		var err error
		notifications, err = pgx.CollectRows(rows, pgx.RowToStructByName[model.Notification])
		if err != nil {
			return fmt.Errorf("Error listing notifications: %w", err)
		}
		return nil
	})

	grp.Go(func() error {
		if err := r.pool.QueryRow(gctx, `SELECT COUNT(*)`+where, userId, workspaceId, params.Unread).Scan(&total); err != nil {
			return fmt.Errorf("Error counting notifications: %w", err)
		}
		return nil
	})

	if err := grp.Wait(); err != nil {
		return dto.PaginationResponse[model.Notification]{}, err
	}

	return dto.PaginationResponse[model.Notification]{Data: notifications, Limit: params.Limit, Page: params.Page, Total: total}, nil
}

func (r *NotificationRepository) CountUnread(parent context.Context, userId, workspaceId uuid.UUID) (int64, error) {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()

	var count int64
	err := r.pool.QueryRow(ctx, `SELECT COUNT(*) FROM notifications WHERE user_id = $1 AND workspace_id = $2 AND in_app AND read_at IS NULL`,
		userId, workspaceId).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("Error counting unread notifications: %w", err)
	}
	return count, nil
}

// MarkRead keeps the first read time if the notification was already read.
func (r *NotificationRepository) MarkRead(parent context.Context, id, userId, workspaceId uuid.UUID) (model.Notification, error) {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()

	rows, _ := r.pool.Query(ctx, `UPDATE notifications SET read_at = COALESCE(read_at, now())
		WHERE id = $1 AND user_id = $2 AND workspace_id = $3 AND in_app
		RETURNING *`, id, userId, workspaceId)

	notification, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[model.Notification])
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Notification{}, codes.ErrNotificationNotFound
	}
	if err != nil {
		return model.Notification{}, fmt.Errorf("Error reading notification: %w", err)
	}
	return notification, nil
}

func (r *NotificationRepository) MarkAllRead(parent context.Context, userId, workspaceId uuid.UUID) (int64, error) {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()

	tag, err := r.pool.Exec(ctx, `UPDATE notifications SET read_at = now()
		WHERE user_id = $1 AND workspace_id = $2 AND in_app AND read_at IS NULL`, userId, workspaceId)
	if err != nil {
		return 0, fmt.Errorf("Error reading all notifications: %w", err)
	}
	return tag.RowsAffected(), nil
}
