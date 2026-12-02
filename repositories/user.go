package repositories

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/cermuel/outpost/codes"
	"github.com/cermuel/outpost/dto"
	"github.com/cermuel/outpost/model"
	"github.com/jackc/pgerrcode"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type UserRepository struct {
	pool *pgxpool.Pool
}

func NewUserRepository(pool *pgxpool.Pool) *UserRepository {
	return &UserRepository{pool: pool}
}

const urlColumns = `id, email, name, avatar_url, created_at, password, reset_token, reset_token_expires_at`

func (r *UserRepository) Create(ctxt context.Context, name string, email string, password string) (model.User, error) {
	ctx, cancel := context.WithTimeout(ctxt, 10*time.Second)
	defer cancel()

	row, _ := r.pool.Query(ctx, `INSERT INTO users (name, email, password) VALUES ($1, $2, $3) RETURNING `+urlColumns+``, name, email, password)

	user, err := pgx.CollectOneRow(row, pgx.RowToStructByName[model.User])

	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == pgerrcode.UniqueViolation {
		return model.User{}, codes.ErrUserExists
	}

	if err != nil {
		return model.User{}, fmt.Errorf("Error creating user: %w", err)
	}

	return user, nil
}

func (r *UserRepository) FindByEmail(ctxt context.Context, email string) (model.User, error) {
	ctx, cancel := context.WithTimeout(ctxt, 10*time.Second)
	defer cancel()

	row, _ := r.pool.Query(ctx, `SELECT * FROM users WHERE email = $1`, email)

	user, err := pgx.CollectOneRow(row, pgx.RowToStructByName[model.User])

	if errors.Is(err, pgx.ErrNoRows) {
		return model.User{}, codes.ErrUserEmailNotFound
	}

	if err != nil {
		return model.User{}, fmt.Errorf("Error finding user: %w", err)
	}

	return user, nil
}

func (r *UserRepository) FindUserMemberByEmail(parent context.Context, email string, workspaceID *uuid.UUID) (dto.UserWithMembership, error) {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()

	rows, err := r.pool.Query(ctx, `
		SELECT u.*, wm.workspace_id, wm.role
		FROM users u
		LEFT JOIN workspace_members wm
		  ON wm.user_id = u.id
		 AND ($2::uuid IS NULL OR wm.workspace_id = $2::uuid)
		WHERE u.email = $1
		ORDER BY wm.created_at, wm.workspace_id
		LIMIT 1
	`, email, workspaceID)
	if err != nil {
		return dto.UserWithMembership{}, fmt.Errorf("finding user: %w", err)
	}

	user, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[dto.UserWithMembership])
	if errors.Is(err, pgx.ErrNoRows) {
		return dto.UserWithMembership{}, codes.ErrUserEmailNotFound
	}
	if err != nil {
		return dto.UserWithMembership{}, fmt.Errorf("reading user: %w", err)
	}

	if workspaceID != nil && user.WorkspaceID == nil {
		return dto.UserWithMembership{}, codes.ErrNotWorkspaceMember
	}

	return user, nil
}

func (r *UserRepository) ForgotPassword(ctxt context.Context, userId uuid.UUID, token string, expiresAt time.Time) error {
	ctx, cancel := context.WithTimeout(ctxt, 10*time.Second)
	defer cancel()

	tags, err := r.pool.Exec(ctx, `UPDATE users SET reset_token = $1, reset_token_expires_at = $2 WHERE id = $3`, token, expiresAt, userId)

	if err != nil {
		return err
	}

	if tags.RowsAffected() == 0 {
		return codes.ErrUserEmailNotFound
	}

	return nil
}

func (r *UserRepository) ResetPassword(ctxt context.Context, userId uuid.UUID, password string) error {
	ctx, cancel := context.WithTimeout(ctxt, 10*time.Second)
	defer cancel()

	tags, err := r.pool.Exec(ctx, `UPDATE users SET reset_token = null, reset_token_expires_at = null, password = $1 WHERE id = $2`, password, userId)

	if err != nil {
		return err
	}

	if tags.RowsAffected() == 0 {
		return codes.ErrUserEmailNotFound
	}

	return nil
}
