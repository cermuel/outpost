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

const userColumns = `id, email, name, avatar_url, created_at, password, reset_token, reset_token_expires_at, email_verified_at, otp_code, otp_expires_at, otp_attempts`

func (r *UserRepository) Create(ctxt context.Context, name string, email string, password string) (model.User, error) {
	ctx, cancel := context.WithTimeout(ctxt, 10*time.Second)
	defer cancel()

	row, _ := r.pool.Query(ctx, `INSERT INTO users (name, email, password) VALUES ($1, $2, $3) RETURNING `+userColumns+``, name, email, password)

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

func (r *UserRepository) FindByID(ctxt context.Context, userId uuid.UUID) (model.User, error) {
	ctx, cancel := context.WithTimeout(ctxt, 10*time.Second)
	defer cancel()

	row, _ := r.pool.Query(ctx, `SELECT * FROM users WHERE id = $1`, userId)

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

func (r *UserRepository) SendCode(ctxt context.Context, userId uuid.UUID, token string, expiresAt time.Time) error {
	ctx, cancel := context.WithTimeout(ctxt, 10*time.Second)
	defer cancel()

	tags, err := r.pool.Exec(ctx, `UPDATE users SET otp_code = $2, otp_expires_at = $3, otp_attempts = 0 WHERE id = $1`, userId, token, expiresAt)

	if err != nil {
		return err
	}

	if tags.RowsAffected() == 0 {
		return codes.ErrUserEmailNotFound
	}

	return nil
}

func (r *UserRepository) VerifyCode(ctxt context.Context, userId uuid.UUID) error {
	ctx, cancel := context.WithTimeout(ctxt, 10*time.Second)
	defer cancel()

	tags, err := r.pool.Exec(ctx, `UPDATE users SET otp_code = null, otp_expires_at = null, otp_attempts = 0, email_verified_at = COALESCE(email_verified_at, now()) WHERE id = $1`, userId)

	if err != nil {
		return err
	}

	if tags.RowsAffected() == 0 {
		return codes.ErrUserEmailNotFound
	}

	return nil
}

func (r *UserRepository) ConsumeOTPAttempt(ctxt context.Context, userId uuid.UUID, maxAttempts int) (string, time.Time, error) {
	ctx, cancel := context.WithTimeout(ctxt, 10*time.Second)
	defer cancel()

	var code string
	var expiresAt time.Time
	err := r.pool.QueryRow(ctx, `
		UPDATE users u
		SET otp_attempts = u.otp_attempts + 1,
		    otp_code = CASE WHEN u.otp_attempts + 1 >= $2 THEN NULL ELSE u.otp_code END,
		    otp_expires_at = CASE WHEN u.otp_attempts + 1 >= $2 THEN NULL ELSE u.otp_expires_at END
		FROM (SELECT id, otp_code, otp_expires_at FROM users WHERE id = $1 FOR UPDATE) old
		WHERE u.id = old.id AND old.otp_code IS NOT NULL AND old.otp_expires_at IS NOT NULL
		RETURNING old.otp_code, old.otp_expires_at
	`, userId, maxAttempts).Scan(&code, &expiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", time.Time{}, codes.ErrInvalidExpiredToken
	}
	if err != nil {
		return "", time.Time{}, fmt.Errorf("consuming otp attempt: %w", err)
	}

	return code, expiresAt, nil
}

func (r *UserRepository) UpdateProfile(ctxt context.Context, userId uuid.UUID, payload dto.UpdateProfilePayload) (model.User, error) {
	ctx, cancel := context.WithTimeout(ctxt, 10*time.Second)
	defer cancel()

	row, err := r.pool.Query(ctx, `
		UPDATE users u
		SET avatar_url = COALESCE($2, avatar_url), name = COALESCE($3, name)
		WHERE u.id = $1
		RETURNING *
	`, userId, payload.AvatarUrl, payload.Name)

	user, err := pgx.CollectOneRow(row, pgx.RowToStructByName[model.User])
	if errors.Is(err, pgx.ErrNoRows) {
		return model.User{}, codes.ErrUserEmailNotFound
	}
	if err != nil {
		return model.User{}, err
	}

	return user, nil
}

func (r *UserRepository) UpdateEmail(ctxt context.Context, userId uuid.UUID, email string) (model.User, error) {
	ctx, cancel := context.WithTimeout(ctxt, 10*time.Second)
	defer cancel()

	row, err := r.pool.Query(ctx, `
		UPDATE users u
		SET email = $2, otp_code = null, otp_expires_at = null, otp_attempts = 0, email_verified_at = now()
		WHERE u.id = $1
		RETURNING *
	`, userId, email)

	user, err := pgx.CollectOneRow(row, pgx.RowToStructByName[model.User])
	if errors.Is(err, pgx.ErrNoRows) {
		return model.User{}, codes.ErrUserEmailNotFound
	}

	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == pgerrcode.UniqueViolation {
		return model.User{}, codes.ErrUserExists
	}
	if err != nil {
		return model.User{}, err
	}

	return user, nil
}
