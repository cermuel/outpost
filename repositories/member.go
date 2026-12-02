package repositories

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"uuid"

	"github.com/cermuel/outpost/codes"
	"github.com/cermuel/outpost/dto"
	"github.com/cermuel/outpost/model"
	"github.com/jackc/pgerrcode"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/sync/errgroup"
)

type MemberRepository struct {
	pool *pgxpool.Pool
}

func NewMemberRepository(pool *pgxpool.Pool) *MemberRepository {
	return &MemberRepository{pool: pool}
}

func (r *MemberRepository) Invite(parent context.Context, in model.WorkspaceMemberInvite) error {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()

	email := strings.ToLower(strings.TrimSpace(in.Email))

	var alreadyMember bool
	err := r.pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM workspace_members wm
			JOIN users u ON u.id = wm.user_id
			WHERE wm.workspace_id = $1 AND lower(u.email) = $2
		)
	`, in.WorkspaceID, email).Scan(&alreadyMember)
	if err != nil {
		return fmt.Errorf("checking membership: %w", err)
	}
	if alreadyMember {
		return codes.ErrMemberExists
	}

	_, err = r.pool.Exec(ctx, `
		INSERT INTO workspace_invites (workspace_id, role, email, expires_at, invited_by, token_hash)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (workspace_id, lower(email)) WHERE accepted_at IS NULL
		DO UPDATE SET
			role = EXCLUDED.role,
			expires_at = EXCLUDED.expires_at,
			invited_by = EXCLUDED.invited_by,
			token_hash = EXCLUDED.token_hash,
			created_at = now()
	`, in.WorkspaceID, in.Role, email, in.ExpiresAt, in.InvitedBy, in.TokenHash)
	if err != nil {
		return fmt.Errorf("creating invite: %w", err)
	}

	return nil
}
func (r *MemberRepository) AcceptInvite(parent context.Context, tokenHash, email string, userID uuid.UUID) error {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("starting transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	var workspaceID uuid.UUID
	var role model.WorkspaceRole

	err = tx.QueryRow(ctx, `
		UPDATE workspace_invites
		SET accepted_at = now()
		WHERE token_hash = $1
		  AND lower(email) = lower($2)
		  AND accepted_at IS NULL
		  AND expires_at > now()
		RETURNING workspace_id, role
	`, tokenHash, email).Scan(&workspaceID, &role)
	if errors.Is(err, pgx.ErrNoRows) {
		return codes.ErrInvalidExpiredToken
	}
	if err != nil {
		return fmt.Errorf("accepting invite: %w", err)
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO workspace_members (workspace_id, user_id, role)
		VALUES ($1, $2, $3)
		ON CONFLICT (workspace_id, user_id) DO NOTHING
	`, workspaceID, userID, role)
	if err != nil {
		return fmt.Errorf("adding member: %w", err)
	}

	if err = tx.Commit(ctx); err != nil {
		return fmt.Errorf("committing: %w", err)
	}

	return nil
}

func (r *MemberRepository) FindInvite(parent context.Context, tokenHash, email string) (dto.InvitePreview, error) {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()

	var p dto.InvitePreview

	err := r.pool.QueryRow(ctx, `
		SELECT w.id, w.name, w.logo, w.color,
		       i.email, i.role, i.expires_at, u.name
		FROM workspace_invites i
		JOIN workspaces w ON w.id = i.workspace_id
		JOIN users u ON u.id = i.invited_by
		WHERE i.token_hash = $1
		  AND lower(i.email) = lower($2)
		  AND i.accepted_at IS NULL
		  AND i.expires_at > now()
	`, tokenHash, email).Scan(
		&p.Workspace.ID, &p.Workspace.Name, &p.Workspace.Logo, &p.Workspace.Color,
		&p.Invite.Email, &p.Invite.Role, &p.Invite.ExpiresAt, &p.Invite.InviterName,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return dto.InvitePreview{}, codes.ErrInvalidExpiredToken
	}
	if err != nil {
		return dto.InvitePreview{}, fmt.Errorf("finding invite: %w", err)
	}

	return p, nil
}

func (r *MemberRepository) Create(ctxt context.Context, newInvite model.WorkspaceMember) error {
	ctx, cancel := context.WithTimeout(ctxt, 10*time.Second)
	defer cancel()

	_, err := r.pool.Exec(ctx, `INSERT INTO workspace_members (workspace_id, role, user_id) VALUES ($1, $2, $3)`, newInvite.WorkspaceID, newInvite.Role, newInvite.UserID)

	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == pgerrcode.UniqueViolation {
		return codes.ErrMemberExists
	}
	if err != nil {
		return fmt.Errorf("Error creating member: %w", err)
	}
	return nil
}

func (r *MemberRepository) FindByUserID(ctxt context.Context, userId uuid.UUID) (*model.WorkspaceMember, error) {

	ctx, cancel := context.WithTimeout(ctxt, 10*time.Second)
	defer cancel()

	rows, _ := r.pool.Query(ctx, `SELECT * FROM workspace_members WHERE user_id = $1`, userId.String())

	member, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[model.WorkspaceMember])

	if errors.Is(err, pgx.ErrNoRows) {
		return nil, codes.ErrMemmberNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("Error finding member: %w", err)
	}

	return &member, nil
}

func (r *MemberRepository) FindByEmail(ctxt context.Context, workspaceId uuid.UUID, email string) (*model.WorkspaceMember, error) {
	ctx, cancel := context.WithTimeout(ctxt, 10*time.Second)
	defer cancel()

	rows, _ := r.pool.Query(ctx, `SELECT * FROM workspace_members WHERE workspace_id = $1 AND email = $2`, workspaceId.String(), email)

	member, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[model.WorkspaceMember])

	if errors.Is(err, pgx.ErrNoRows) {
		return nil, codes.ErrMemmberNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("Error finding member: %w", err)
	}

	return &member, nil
}

func (r *MemberRepository) GetInvites(ctxt context.Context, workspaceId uuid.UUID, params dto.PaginationPayload) (dto.PaginationResponse[dto.WorkspaceMemberInviteResponse], error) {
	ctx, cancel := context.WithTimeout(ctxt, 10*time.Second)
	defer cancel()

	grp, gtxt := errgroup.WithContext(ctx)

	var zero dto.PaginationResponse[dto.WorkspaceMemberInviteResponse]
	var invites []dto.WorkspaceMemberInviteResponse
	var total int64

	limit := min(params.Limit, 100)
	if limit < 1 {
		limit = 20
	}
	page := max(params.Page, 1)

	order := "DESC"
	if strings.EqualFold(params.Order, "asc") {
		order = "ASC"
	}

	sort := "created_at"
	switch params.Sort {
	case "email", "expires_at", "role", "accepted_at", "invited_by":
		sort = params.Sort
	}

	search := strings.TrimSpace(params.Search)

	where := `
		WHERE workspace_id = $1
		AND (
			strpos(lower(email), lower($2::text)) > 0
			OR strpos(role::text, lower($2::text)) > 0
		)`

	query := fmt.Sprintf(`
		SELECT id, workspace_id, role, email, created_at, expires_at, invited_by, accepted_at
		FROM workspace_invites
		%s
		ORDER BY %s %s, id
		LIMIT $3 OFFSET $4
	`, where, sort, order)

	grp.Go(func() error {
		rows, err := r.pool.Query(gtxt, query, workspaceId, search, limit, (page-1)*limit)
		if err != nil {
			return fmt.Errorf("listing invites: %w", err)
		}
		invites, err = pgx.CollectRows(rows, pgx.RowToStructByName[dto.WorkspaceMemberInviteResponse])
		if err != nil {
			return fmt.Errorf("reading invites: %w", err)
		}
		return nil
	})

	grp.Go(func() error {
		err := r.pool.QueryRow(gtxt,
			`SELECT COUNT(*) FROM workspace_invites `+where,
			workspaceId, search,
		).Scan(&total)
		if err != nil {
			return fmt.Errorf("counting invites: %w", err)
		}
		return nil
	})

	if err := grp.Wait(); err != nil {
		return zero, err
	}

	return dto.PaginationResponse[dto.WorkspaceMemberInviteResponse]{
		Data:  invites,
		Limit: limit,
		Page:  page,
		Total: total,
	}, nil
}

func (r *MemberRepository) GetMembers(parent context.Context, workspaceID uuid.UUID, params dto.PaginationPayload) (dto.PaginationResponse[dto.WorkspaceMemberWithUserResponse], error) {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()

	var zero dto.PaginationResponse[dto.WorkspaceMemberWithUserResponse]
	var members []dto.WorkspaceMemberWithUserResponse
	var total int64

	limit := min(params.Limit, 100)
	if limit < 1 {
		limit = 20
	}
	page := max(params.Page, 1)

	order := "DESC"
	if strings.EqualFold(params.Order, "asc") {
		order = "ASC"
	}

	sort := "wm.created_at"
	switch params.Sort {
	case "name":
		sort = "u.name"
	case "email":
		sort = "u.email"
	case "role":
		sort = "wm.role"
	}

	search := strings.TrimSpace(params.Search)

	from := `
		FROM workspace_members wm
		JOIN users u ON u.id = wm.user_id
		WHERE wm.workspace_id = $1
		AND (
			strpos(lower(u.name), lower($2::text)) > 0
			OR strpos(lower(u.email), lower($2::text)) > 0
			OR strpos(wm.role::text, lower($2::text)) > 0
		)`

	query := fmt.Sprintf(`
		SELECT wm.role, wm.user_id, wm.workspace_id, wm.created_at, u.email, u.name, u.avatar_url
		%s
		ORDER BY %s %s, wm.user_id
		LIMIT $3 OFFSET $4
	`, from, sort, order)

	grp, gctx := errgroup.WithContext(ctx)

	grp.Go(func() error {
		rows, err := r.pool.Query(gctx, query, workspaceID, search, limit, (page-1)*limit)
		if err != nil {
			return fmt.Errorf("listing members: %w", err)
		}

		members, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (dto.WorkspaceMemberWithUserResponse, error) {
			var m dto.WorkspaceMemberWithUserResponse
			err := row.Scan(&m.Role, &m.UserID, &m.WorkspaceID, &m.CreatedAt, &m.User.Email, &m.User.Name, &m.User.AvatarUrl)
			return m, err
		})
		if err != nil {
			return fmt.Errorf("reading members: %w", err)
		}
		return nil
	})

	grp.Go(func() error {
		if err := r.pool.QueryRow(gctx, `SELECT COUNT(*) `+from, workspaceID, search).Scan(&total); err != nil {
			return fmt.Errorf("counting members: %w", err)
		}
		return nil
	})

	if err := grp.Wait(); err != nil {
		return zero, err
	}

	return dto.PaginationResponse[dto.WorkspaceMemberWithUserResponse]{
		Data:  members,
		Limit: limit,
		Page:  page,
		Total: total,
	}, nil
}

func (r *MemberRepository) FindRole(parent context.Context, workspaceID, userID uuid.UUID) (model.WorkspaceRole, error) {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()

	var role model.WorkspaceRole
	err := r.pool.QueryRow(ctx,
		`SELECT role FROM workspace_members WHERE workspace_id = $1 AND user_id = $2`,
		workspaceID, userID,
	).Scan(&role)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", codes.ErrMemmberNotFound
	}
	if err != nil {
		return "", fmt.Errorf("finding member role: %w", err)
	}

	return role, nil
}

func (r *MemberRepository) Remove(parent context.Context, workspaceID, userID uuid.UUID) error {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()

	tag, err := r.pool.Exec(ctx, `
		DELETE FROM workspace_members
		WHERE workspace_id = $1 AND user_id = $2 AND role <> 'owner'
	`, workspaceID, userID)
	if err != nil {
		return fmt.Errorf("removing member: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return codes.ErrMemmberNotFound
	}

	return nil
}

func (r *MemberRepository) UpdateRole(parent context.Context, workspaceID, userID uuid.UUID, role model.WorkspaceRole) error {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()

	tag, err := r.pool.Exec(ctx, `
		UPDATE workspace_members SET role = $3
		WHERE workspace_id = $1 AND user_id = $2 AND role <> 'owner'
	`, workspaceID, userID, role)
	if err != nil {
		return fmt.Errorf("updating member role: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return codes.ErrMemmberNotFound
	}

	return nil
}

func (r *MemberRepository) CancelInvite(parent context.Context, workspaceID, inviteID uuid.UUID) error {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()

	tag, err := r.pool.Exec(ctx, `
		DELETE FROM workspace_invites
		WHERE id = $1 AND workspace_id = $2 AND accepted_at IS NULL
	`, inviteID, workspaceID)
	if err != nil {
		return fmt.Errorf("cancelling invite: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return codes.ErrInviteNotFound
	}

	return nil
}
