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

const formLinkColumns = `l.id, l.form_id, l.name, l.ref, l.utm_source, l.utm_medium, l.utm_campaign, l.utm_term, l.utm_content, l.created_by, l.created_at, l.updated_at`

type FormLinkRepository struct {
	pool *pgxpool.Pool
}

func NewFormLinkRepository(pool *pgxpool.Pool) *FormLinkRepository {
	return &FormLinkRepository{pool: pool}
}

func scanFormLink(row pgx.Row, l *model.FormLink, extra ...any) error {
	return row.Scan(append([]any{
		&l.ID, &l.FormID, &l.Name, &l.Ref, &l.UtmSource, &l.UtmMedium, &l.UtmCampaign, &l.UtmTerm, &l.UtmContent,
		&l.CreatedBy, &l.CreatedAt, &l.UpdatedAt,
	}, extra...)...)
}

func (lr *FormLinkRepository) List(parent context.Context, formId, workspaceId uuid.UUID) ([]dto.FormLinkWithStats, error) {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()

	rows, err := lr.pool.Query(ctx,
		`SELECT `+formLinkColumns+`,
		        count(r.id),
		        count(r.id) FILTER (WHERE r.answers <> '{}'::jsonb),
		        count(r.id) FILTER (WHERE r.submitted_at IS NOT NULL)
		 FROM form_links l
		 JOIN forms f ON f.id = l.form_id
		 LEFT JOIN responses r ON r.form_id = l.form_id AND r.meta->>'ref' = l.ref AND r.deleted_at IS NULL
		 WHERE l.form_id = $1 AND f.workspace_id = $2 AND f.deleted_at IS NULL
		 GROUP BY l.id
		 ORDER BY l.created_at DESC`,
		formId, workspaceId)
	if err != nil {
		return nil, fmt.Errorf("Error listing form links: %w", err)
	}
	defer rows.Close()

	links := []dto.FormLinkWithStats{}
	for rows.Next() {
		var l dto.FormLinkWithStats
		if err := scanFormLink(rows, &l.FormLink, &l.Stats.Visitors, &l.Stats.Started, &l.Stats.Completed); err != nil {
			return nil, fmt.Errorf("Error reading form link: %w", err)
		}
		links = append(links, l)
	}
	return links, rows.Err()
}

func (lr *FormLinkRepository) TakenRefs(parent context.Context, formId uuid.UUID) (map[string]bool, error) {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()

	rows, err := lr.pool.Query(ctx, `SELECT ref FROM form_links WHERE form_id = $1`, formId)
	if err != nil {
		return nil, fmt.Errorf("Error listing link refs: %w", err)
	}
	refs, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("Error reading link refs: %w", err)
	}

	taken := make(map[string]bool, len(refs))
	for _, ref := range refs {
		taken[ref] = true
	}
	return taken, nil
}

func (lr *FormLinkRepository) Create(parent context.Context, formId, workspaceId, userId uuid.UUID, ref string, payload dto.CreateFormLinkPayload) (model.FormLink, error) {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()

	var link model.FormLink
	err := scanFormLink(lr.pool.QueryRow(ctx,
		`INSERT INTO form_links AS l (form_id, name, ref, utm_source, utm_medium, utm_campaign, utm_term, utm_content, created_by)
		 SELECT f.id, $3, $4, $5, $6, $7, $8, $9, $10
		 FROM forms f
		 WHERE f.id = $1 AND f.workspace_id = $2 AND f.deleted_at IS NULL
		 RETURNING `+formLinkColumns,
		formId, workspaceId, payload.Name, ref,
		payload.UtmSource, payload.UtmMedium, payload.UtmCampaign, payload.UtmTerm, payload.UtmContent, userId), &link)

	var pgErr *pgconn.PgError
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return link, codes.ErrFormNotFound
	case errors.As(err, &pgErr) && pgErr.Code == pgerrcode.UniqueViolation:
		return link, codes.ErrFormLinkExists
	case err != nil:
		return link, fmt.Errorf("Error creating form link: %w", err)
	}
	return link, nil
}

func (lr *FormLinkRepository) Update(parent context.Context, id, formId, workspaceId uuid.UUID, payload dto.UpdateFormLinkPayload) (model.FormLink, error) {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()

	var link model.FormLink
	err := scanFormLink(lr.pool.QueryRow(ctx,
		`UPDATE form_links l
		 SET name = $4, utm_source = $5, utm_medium = $6, utm_campaign = $7, utm_term = $8, utm_content = $9, updated_at = now()
		 FROM forms f
		 WHERE l.id = $1 AND l.form_id = $2 AND f.id = l.form_id AND f.workspace_id = $3 AND f.deleted_at IS NULL
		 RETURNING `+formLinkColumns,
		id, formId, workspaceId, payload.Name,
		payload.UtmSource, payload.UtmMedium, payload.UtmCampaign, payload.UtmTerm, payload.UtmContent), &link)
	if errors.Is(err, pgx.ErrNoRows) {
		return link, codes.ErrFormLinkNotFound
	}
	if err != nil {
		return link, fmt.Errorf("Error updating form link: %w", err)
	}
	return link, nil
}

func (lr *FormLinkRepository) Delete(parent context.Context, id, formId, workspaceId uuid.UUID) error {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()

	tag, err := lr.pool.Exec(ctx,
		`DELETE FROM form_links l
		 USING forms f
		 WHERE l.id = $1 AND l.form_id = $2 AND f.id = l.form_id AND f.workspace_id = $3 AND f.deleted_at IS NULL`,
		id, formId, workspaceId)
	if err != nil {
		return fmt.Errorf("Error deleting form link: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return codes.ErrFormLinkNotFound
	}
	return nil
}
