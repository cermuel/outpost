package repositories

import (
	"context"
	"fmt"
	"uuid"

	"github.com/cermuel/outpost/codes"
	"github.com/cermuel/outpost/dto"
	"github.com/jackc/pgx/v5"
)

type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func checkSubmitGuard(ctx context.Context, tx pgx.Tx, guard dto.SubmitGuard) error {
	if guard.Limit == nil && !guard.OncePer {
		return nil
	}
	if _, err := tx.Exec(ctx, `SELECT 1 FROM forms WHERE id = $1 FOR UPDATE`, guard.FormID); err != nil {
		return fmt.Errorf("Error locking form: %w", err)
	}
	if guard.Limit != nil {
		reached, err := limitReached(ctx, tx, guard.FormID, *guard.Limit)
		if err != nil {
			return err
		}
		if reached {
			return codes.ErrResponseLimitReached
		}
	}
	if guard.OncePer {
		done, err := hasResponded(ctx, tx, guard.FormID, guard.Respondent, guard.ClientID)
		if err != nil {
			return err
		}
		if done {
			return codes.ErrAlreadyResponded
		}
	}
	return nil
}

func limitReached(ctx context.Context, q querier, formId uuid.UUID, limit int) (bool, error) {
	var reached bool
	err := q.QueryRow(ctx,
		`SELECT count(*) >= $2 FROM responses WHERE form_id = $1 AND submitted_at IS NOT NULL AND deleted_at IS NULL AND import_hash IS NULL`,
		formId, limit).Scan(&reached)
	if err != nil {
		return false, fmt.Errorf("Error checking response limit: %w", err)
	}
	return reached, nil
}

func hasResponded(ctx context.Context, q querier, formId uuid.UUID, respondent, clientId string) (bool, error) {
	var done bool
	err := q.QueryRow(ctx,
		`SELECT EXISTS (
			SELECT 1 FROM responses
			WHERE form_id = $1 AND submitted_at IS NOT NULL AND deleted_at IS NULL
			AND (meta->>'respondent' = $2 OR ($3 <> '' AND meta->>'client_id' = $3))
		 )`,
		formId, respondent, clientId).Scan(&done)
	if err != nil {
		return false, fmt.Errorf("Error checking respondent: %w", err)
	}
	return done, nil
}

func (r *ResponseRepository) LimitReached(ctx context.Context, formId uuid.UUID, limit int) (bool, error) {
	return limitReached(ctx, r.pool, formId, limit)
}

func (r *ResponseRepository) HasResponded(ctx context.Context, formId uuid.UUID, respondent, clientId string) (bool, error) {
	return hasResponded(ctx, r.pool, formId, respondent, clientId)
}
