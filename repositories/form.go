package repositories

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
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

type FormRepository struct {
	pool *pgxpool.Pool
}

func NewFormRepository(pool *pgxpool.Pool) *FormRepository {
	return &FormRepository{pool: pool}
}

const formSummaryColumns = `id, public_id, title, field_count, status, created_by, created_at, updated_at, published_at, closes_at, deleted_at`

func (fr *FormRepository) Create(parent context.Context, publicId string, userId uuid.UUID, workspaceId uuid.UUID) (uuid.UUID, error) {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()

	var id uuid.UUID

	err := fr.pool.QueryRow(ctx, `INSERT INTO forms (public_id, created_by, workspace_id, draft) VALUES ($1, $2, $3, $4) RETURNING id`, publicId, userId, workspaceId, json.RawMessage("{}")).Scan(&id)

	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == pgerrcode.UniqueViolation {
		return uuid.Nil(), codes.ErrPublicIdExists
	}
	if err != nil {
		return uuid.Nil(), fmt.Errorf("Error creating form: %w", err)
	}

	return id, nil
}

func (fr *FormRepository) FindById(parent context.Context, id uuid.UUID, workspaceId uuid.UUID) (model.Form, error) {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()

	row, _ := fr.pool.Query(ctx, `SELECT * FROM forms WHERE id = $1 AND workspace_id = $2 AND deleted_at IS null`, id, workspaceId)

	form, err := pgx.CollectOneRow(row, pgx.RowToStructByName[model.Form])

	if errors.Is(err, pgx.ErrNoRows) {
		return model.Form{}, codes.ErrFormNotFound
	}
	if err != nil {
		return model.Form{}, fmt.Errorf("Error finding form: %w", err)
	}

	return form, nil
}

func (fr *FormRepository) PublishForm(parent context.Context, id uuid.UUID, workspaceId uuid.UUID, userId uuid.UUID) (int, error) {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()

	tx, err := fr.pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("Error creating transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	var draft json.RawMessage
	err = tx.QueryRow(ctx,
		`SELECT draft FROM forms WHERE id = $1 AND workspace_id = $2 AND deleted_at IS NULL FOR UPDATE`,
		id, workspaceId).Scan(&draft)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, codes.ErrFormNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("Error loading form for publish: %w", err)
	}

	var versionId uuid.UUID
	var version int
	err = tx.QueryRow(ctx,
		`INSERT INTO form_versions (form_id, version, schema, published_by)
		 VALUES ($1, (SELECT COALESCE(MAX(version), 0) + 1 FROM form_versions WHERE form_id = $1), $2, $3)
		 RETURNING id, version`,
		id, draft, userId).Scan(&versionId, &version)
	if err != nil {
		return 0, fmt.Errorf("Error creating form version: %w", err)
	}

	_, err = tx.Exec(ctx,
		`UPDATE forms
		 SET status = CASE WHEN status = 'closed' THEN status ELSE 'published' END, published_version_id = $2, published_at = now(), updated_by = $3, updated_at = now()
		 WHERE id = $1`,
		id, versionId, userId)
	if err != nil {
		return 0, fmt.Errorf("Error updating form for publish: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("Error committing transaction: %w", err)
	}
	return version, nil
}

func (fr *FormRepository) FindByPublicId(parent context.Context, publicId string) (dto.PublicForm, error) {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()

	var form dto.PublicForm
	err := fr.pool.QueryRow(ctx,
		`SELECT f.id, v.id, f.public_id, f.title, f.status, f.settings, f.closes_at,
		        v.schema, v.version,
		        w.name, w.logo, w.color
		 FROM forms f
		 JOIN form_versions v ON v.id = f.published_version_id
		 JOIN workspaces w ON w.id = f.workspace_id
		 WHERE f.public_id = $1 AND f.deleted_at IS NULL`,
		publicId).Scan(
		&form.FormID, &form.VersionID, &form.PublicID, &form.Title, &form.Status, &form.Settings, &form.ClosesAt,
		&form.Schema, &form.Version,
		&form.Workspace.Name, &form.Workspace.Logo, &form.Workspace.Color,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return dto.PublicForm{}, codes.ErrFormNotFound
	}
	if err != nil {
		return dto.PublicForm{}, fmt.Errorf("Error finding form: %w", err)
	}

	return form, nil
}

func (fr *FormRepository) GetForms(ctxt context.Context, workspaceId uuid.UUID, params dto.FormListPayload, trashed bool) (dto.PaginationResponse[dto.FormSummary], error) {
	ctx, cancel := context.WithTimeout(ctxt, 10*time.Second)
	defer cancel()

	grp, gtxt := errgroup.WithContext(ctx)

	var zero dto.PaginationResponse[dto.FormSummary]
	var forms []dto.FormSummary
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
	if trashed {
		sort = "deleted_at"
	}
	switch params.Sort {
	case "status", "updated_at", "published_at", "deleted_at":
		sort = params.Sort
	}

	search := strings.TrimSpace(params.Search)

	var args []any
	addArg := func(arg any) string {
		args = append(args, arg)
		return "$" + strconv.Itoa(len(args))
	}

	where := `
		WHERE workspace_id = ` + addArg(workspaceId) + `
		AND strpos(lower(title), lower(` + addArg(search) + `::text)) > 0 AND deleted_at IS null`

	if trashed {
		where += ` AND deleted_at IS NOT NULL`
	} else {
		where += ` AND deleted_at IS NULL`
	}

	if params.CreatedBy != "" {
		where += ` AND created_by = ` + addArg(params.CreatedBy) + ``
	}
	if params.Status != "" {
		where += ` AND status = ` + addArg(params.Status) + ``
	}

	whereArgs := slices.Clone(args)
	query := fmt.Sprintf(`
		SELECT `+formSummaryColumns+`
		FROM forms
		%s
		ORDER BY %s %s, id
		LIMIT `+addArg(limit)+` OFFSET `+addArg((page-1)*limit)+`
	`, where, sort, order)

	grp.Go(func() error {
		rows, err := fr.pool.Query(gtxt, query, args...)
		if err != nil {
			return fmt.Errorf("Error listing forms: %w", err)
		}
		forms, err = pgx.CollectRows(rows, pgx.RowToStructByName[dto.FormSummary])
		if err != nil {
			return fmt.Errorf("Error reading forms: %w", err)
		}
		return nil
	})

	grp.Go(func() error {
		err := fr.pool.QueryRow(gtxt,
			`SELECT COUNT(*) FROM forms `+where,
			whereArgs...,
		).Scan(&total)
		if err != nil {
			return fmt.Errorf("Error getting form count: %w", err)
		}
		return nil
	})

	if err := grp.Wait(); err != nil {
		return zero, err
	}

	if forms == nil {
		forms = []dto.FormSummary{}
	}

	return dto.PaginationResponse[dto.FormSummary]{
		Data:  forms,
		Limit: limit,
		Page:  page,
		Total: total,
	}, nil
}

func (fr *FormRepository) UpdateDraft(parent context.Context, id, workspaceId, userId uuid.UUID, draft json.RawMessage, title string, fieldCount int) (time.Time, error) {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()

	var updatedAt time.Time
	err := fr.pool.QueryRow(ctx,
		`UPDATE forms
		 SET draft = $1, title = $2, field_count = $3, updated_by = $4, updated_at = now()
		 WHERE id = $5 AND workspace_id = $6 AND deleted_at IS NULL
		 RETURNING updated_at`,
		draft, title, fieldCount, userId, id, workspaceId).Scan(&updatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return time.Time{}, codes.ErrFormNotFound
	}
	if err != nil {
		return time.Time{}, fmt.Errorf("Error updating form: %w", err)
	}
	return updatedAt, nil
}

func (fr *FormRepository) UpdateSettings(parent context.Context, id, workspaceId, userId uuid.UUID, payload dto.UpdateFormSettingsPayload) (dto.FormSettingsResult, error) {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()

	var result dto.FormSettingsResult
	err := fr.pool.QueryRow(ctx,
		`UPDATE forms
		 SET settings = $1, closes_at = $2, updated_by = $3,
		     status = CASE WHEN $4::form_status IS NULL OR status = 'draft' THEN status ELSE $4::form_status END
		 WHERE id = $5 AND workspace_id = $6 AND deleted_at IS NULL
		 RETURNING status, closes_at`,
		payload.Settings, payload.ClosesAt, userId, payload.Status, id, workspaceId).Scan(&result.Status, &result.ClosesAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return result, codes.ErrFormNotFound
	}
	if err != nil {
		return result, fmt.Errorf("Error updating form settings: %w", err)
	}
	return result, nil
}

func (fr *FormRepository) SoftDelete(parent context.Context, id, workspaceId uuid.UUID) error {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()

	tag, err := fr.pool.Exec(ctx,
		`UPDATE forms SET deleted_at = now() WHERE id = $1 AND workspace_id = $2 AND deleted_at IS NULL`,
		id, workspaceId)
	if err != nil {
		return fmt.Errorf("Error deleting form: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return codes.ErrFormNotFound
	}
	return nil
}

func (fr *FormRepository) Restore(parent context.Context, id, workspaceId uuid.UUID) error {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()

	tag, err := fr.pool.Exec(ctx,
		`UPDATE forms SET deleted_at = NULL WHERE id = $1 AND workspace_id = $2 AND deleted_at IS NOT NULL`,
		id, workspaceId)
	if err != nil {
		return fmt.Errorf("Error restoring form: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return codes.ErrFormNotFound
	}
	return nil
}

func (fr *FormRepository) CountActive(parent context.Context, workspaceId uuid.UUID) (int, error) {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()

	var count int
	err := fr.pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM forms WHERE workspace_id = $1 AND deleted_at IS NULL`,
		workspaceId).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("Error counting forms: %w", err)
	}
	return count, nil
}
