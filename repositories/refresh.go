package repositories

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/cermuel/outpost/codes"
	"github.com/cermuel/outpost/dto"
	"github.com/cermuel/outpost/services"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type RefreshTokenRepository struct {
	pool *pgxpool.Pool
}

func NewRefreshTokenRepo(pool *pgxpool.Pool) *RefreshTokenRepository {
	return &RefreshTokenRepository{pool: pool}

}

func (r *RefreshTokenRepository) Create(ctx context.Context, userID uuid.UUID, hash string) (time.Time, error) {
	var expiresAt time.Time
	err := r.pool.QueryRow(ctx,
		`INSERT INTO refresh_tokens (user_id, token_hash, expires_at) VALUES ($1, $2, $3) RETURNING expires_at`,
		userID, hash, time.Now().Add(services.RefreshTokenTTL)).Scan(&expiresAt)
	return expiresAt, err
}

func (r *RefreshTokenRepository) Rotate(ctx context.Context, oldHash, newHash string, workspaceID *uuid.UUID) (dto.UserWithMembership, time.Time, error) {
	var empty dto.UserWithMembership

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return empty, time.Time{}, err
	}
	defer tx.Rollback(ctx)

	var tokenID int64
	var userID uuid.UUID
	var familyID string
	var expiresAt time.Time
	var revokedAt *time.Time

	err = tx.QueryRow(ctx,
		`SELECT id, user_id, family_id, expires_at, revoked_at
		 FROM refresh_tokens WHERE token_hash = $1 FOR UPDATE`, oldHash,
	).Scan(&tokenID, &userID, &familyID, &expiresAt, &revokedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return empty, time.Time{}, codes.ErrRefreshInvalid
	}
	if err != nil {
		return empty, time.Time{}, err
	}

	if revokedAt != nil {
		_, err = tx.Exec(ctx,
			`UPDATE refresh_tokens SET revoked_at = now()
			 WHERE family_id = $1 AND revoked_at IS NULL`, familyID)
		if err != nil {
			return empty, time.Time{}, err
		}
		if err = tx.Commit(ctx); err != nil {
			return empty, time.Time{}, err
		}
		return empty, time.Time{}, codes.ErrRefreshReused
	}

	if time.Now().After(expiresAt) {
		return empty, time.Time{}, codes.ErrRefreshInvalid
	}

	if _, err = tx.Exec(ctx, `UPDATE refresh_tokens SET revoked_at = now() WHERE id = $1`, tokenID); err != nil {
		return empty, time.Time{}, err
	}

	var newExpiresAt time.Time
	err = tx.QueryRow(ctx,
		`INSERT INTO refresh_tokens (user_id, token_hash, family_id, expires_at)
		 VALUES ($1, $2, $3, $4) RETURNING expires_at`,
		userID, newHash, familyID, time.Now().Add(services.RefreshTokenTTL),
	).Scan(&newExpiresAt)
	if err != nil {
		return empty, time.Time{}, err
	}

	rows, err := tx.Query(ctx, `
		SELECT u.*, wm.workspace_id, wm.role
		FROM users u
		LEFT JOIN workspace_members wm
		  ON wm.user_id = u.id
		 AND ($2::uuid IS NULL OR wm.workspace_id = $2::uuid)
		WHERE u.id = $1
		ORDER BY wm.created_at, wm.workspace_id
		LIMIT 1
	`, userID, workspaceID)
	if err != nil {
		return empty, time.Time{}, err
	}

	user, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[dto.UserWithMembership])
	if err != nil {
		return empty, time.Time{}, err
	}

	if workspaceID != nil && user.WorkspaceID == nil {
		return empty, time.Time{}, codes.ErrNotWorkspaceMember
	}

	if err = tx.Commit(ctx); err != nil {
		return empty, time.Time{}, err
	}

	return user, newExpiresAt, nil
}
func (r *RefreshTokenRepository) RevokeFamily(ctx context.Context, hash string) error {
	_, err := r.pool.Exec(ctx,
		`UPDATE refresh_tokens SET revoked_at = now()
		 WHERE family_id = (SELECT family_id FROM refresh_tokens WHERE token_hash = $1)
		   AND revoked_at IS NULL`, hash)
	return err
}

func (r *RefreshTokenRepository) RevokeAllForUser(ctx context.Context, userID uuid.UUID) error {
	_, err := r.pool.Exec(ctx,
		`UPDATE refresh_tokens SET revoked_at = now()
		 WHERE user_id = $1 AND revoked_at IS NULL`, userID)
	if err != nil {
		return fmt.Errorf("Error revoking user refresh tokens: %w", err)
	}

	return nil
}
