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

type WorkspaceRepository struct {
	pool *pgxpool.Pool
}

const workspaceColumns = `id, name, slug, plan, created_by, created_at, onboarding_responses, onboarding_completed_at, logo, color, logo_id`

func NewWorkspaceRepository(pool *pgxpool.Pool) *WorkspaceRepository {
	return &WorkspaceRepository{pool: pool}
}

func (r *WorkspaceRepository) Create(ctxt context.Context, name string, slug string, createdBy uuid.UUID) (model.Workspace, error) {
	ctx, cancel := context.WithTimeout(ctxt, 10*time.Second)
	defer cancel()

	tx, txErr := r.pool.Begin(ctx)
	if txErr != nil {
		return model.Workspace{}, fmt.Errorf("Error starting transacxtion: %w", txErr)
	}
	defer tx.Rollback(ctx)

	row, _ := tx.Query(ctx, `INSERT INTO workspaces (name, slug, created_by) VALUES ($1, $2, $3) RETURNING `+workspaceColumns+``, name, slug, createdBy.String())

	workspace, err := pgx.CollectOneRow(row, pgx.RowToStructByName[model.Workspace])

	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == pgerrcode.UniqueViolation {
		return model.Workspace{}, codes.ErrWorkspaceExists
	}

	if err != nil {
		return model.Workspace{}, fmt.Errorf("Error creating workspace: %w", err)
	}

	_, memberErr := tx.Exec(ctx, `INSERT INTO workspace_members (workspace_id, role, user_id) VALUES ($1, $2, $3)`, workspace.ID, model.OwnerRole, createdBy)

	if memberErr != nil {
		return model.Workspace{}, fmt.Errorf("Error creating member: %w", memberErr)
	}

	return workspace, tx.Commit(ctx)
}

func (r *WorkspaceRepository) FreeSlug(parent context.Context, slug string) (bool, error) {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()

	var taken bool

	err := r.pool.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM workspaces WHERE slug = $1)`,
		slug,
	).Scan(&taken)
	if err != nil {
		return false, fmt.Errorf("checking slug: %w", err)
	}

	return !taken, nil
}

func (r *WorkspaceRepository) FindById(ctxt context.Context, id uuid.UUID) (model.Workspace, error) {
	ctx, cancel := context.WithTimeout(ctxt, 10*time.Second)
	defer cancel()

	row, _ := r.pool.Query(ctx, `SELECT * FROM workspaces WHERE id = $1`, id.String())

	user, err := pgx.CollectOneRow(row, pgx.RowToStructByName[model.Workspace])

	if errors.Is(err, pgx.ErrNoRows) {
		return model.Workspace{}, codes.ErrWorkspaceNotFound
	}

	if err != nil {
		return model.Workspace{}, fmt.Errorf("Error finding workspace: %w", err)
	}

	return user, nil
}

func (r *WorkspaceRepository) GetMine(ctx context.Context, userID uuid.UUID) ([]dto.MyWorkspace, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT w.id, w.name, w.slug, w.plan, w.created_by, w.created_at, w.color, w.logo, wm.role
		FROM workspace_members wm
		JOIN workspaces w ON w.id = wm.workspace_id
		WHERE wm.user_id = $1
		ORDER BY w.name
	`, userID)
	if err != nil {
		return nil, fmt.Errorf("Error getting workspaces: %w", err)
	}

	return pgx.CollectRows(rows, pgx.RowToStructByName[dto.MyWorkspace])
}

func (r *WorkspaceRepository) Update(parent context.Context, workspaceID uuid.UUID, p dto.UpdateWorkspacePayload) (model.Workspace, error) {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()

	rows, err := r.pool.Query(ctx, `
		UPDATE workspaces SET
			name = COALESCE($2, name),
			color = COALESCE($3, color),
			onboarding_responses = COALESCE($4::jsonb, onboarding_responses),
			onboarding_completed_at = CASE
				WHEN $5::boolean THEN COALESCE(onboarding_completed_at, now())
				ELSE onboarding_completed_at
			END
		WHERE id = $1
		RETURNING *
	`, workspaceID, p.Name, p.Color, p.OnboardingResponses, p.OnboardingCompleted)
	if err != nil {
		return model.Workspace{}, fmt.Errorf("updating workspace: %w", err)
	}

	w, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[model.Workspace])
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Workspace{}, codes.ErrWorkspaceNotFound
	}
	if err != nil {
		return model.Workspace{}, fmt.Errorf("reading workspace: %w", err)
	}

	return w, nil
}

func (r *WorkspaceRepository) UpdateLogo(parent context.Context, workspaceID uuid.UUID, p dto.UpdateWorkspaceLogoPayload) (*string, error) {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()

	var oldId *string

	idErr := r.pool.QueryRow(ctx, `SELECT logo_id FROM workspaces WHERE id = $1`, workspaceID).Scan(&oldId)
	if errors.Is(idErr, pgx.ErrNoRows) {
		return nil, codes.ErrWorkspaceNotFound
	}
	if idErr != nil {
		return nil, fmt.Errorf("Error getting old workspace logo: %w", idErr)
	}

	tags, err := r.pool.Exec(ctx, `
		UPDATE workspaces SET
			logo = COALESCE($2, logo),
			logo_id = COALESCE($3, logo_id)
		WHERE id = $1
		RETURNING *
	`, workspaceID, p.Logo, p.LogoId)
	if err != nil {
		return nil, fmt.Errorf("Error updating workspace logo: %w", err)
	}

	if tags.RowsAffected() == 0 {
		return nil, codes.ErrWorkspaceNotFound
	}

	return oldId, nil
}

func (r *WorkspaceRepository) RemoveLogo(parent context.Context, workspaceID uuid.UUID) (*string, error) {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()

	var oldLogoID *string

	err := r.pool.QueryRow(ctx, `
		UPDATE workspaces w
		SET logo = NULL, logo_id = NULL
		FROM (SELECT id, logo_id FROM workspaces WHERE id = $1 FOR UPDATE) old
		WHERE w.id = old.id
		RETURNING old.logo_id
	`, workspaceID).Scan(&oldLogoID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, codes.ErrWorkspaceNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("removing workspace logo: %w", err)
	}

	return oldLogoID, nil
}
