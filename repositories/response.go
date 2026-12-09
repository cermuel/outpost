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
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/sync/errgroup"
)

type ResponseRepository struct {
	pool *pgxpool.Pool
}

func NewResponseRepository(pool *pgxpool.Pool) *ResponseRepository {
	return &ResponseRepository{pool: pool}
}

func (r *ResponseRepository) Create(parent context.Context, formId, versionId uuid.UUID, meta json.RawMessage) (uuid.UUID, error) {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()

	var id uuid.UUID
	err := r.pool.QueryRow(ctx,
		`INSERT INTO responses (form_id, version_id, answers, meta)
		 VALUES ($1, $2, '{}', $3)
		 RETURNING id`,
		formId, versionId, meta).Scan(&id)
	if err != nil {
		return uuid.Nil(), fmt.Errorf("Error creating response: %w", err)
	}
	return id, nil
}

func (r *ResponseRepository) FindById(parent context.Context, id uuid.UUID, workspaceId uuid.UUID) (model.Response, error) {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()

	rows, _ := r.pool.Query(ctx,
		`SELECT r.id, r.form_id, r.version_id, r.answers, r.meta, r.started_at, r.submitted_at
		 FROM responses r
		 JOIN forms f ON f.id = r.form_id
		 WHERE r.id = $1 AND f.workspace_id = $2 AND f.deleted_at IS NULL AND r.deleted_at IS NULL`,
		id, workspaceId)

	response, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[model.Response])

	if errors.Is(err, pgx.ErrNoRows) {
		return model.Response{}, codes.ErrResponseNotFound
	}
	if err != nil {
		return model.Response{}, fmt.Errorf("Error finding response: %w", err)
	}

	return response, nil
}

func (r *ResponseRepository) List(parent context.Context, workspaceId uuid.UUID, params dto.ResponseListPayload, trashed bool) (dto.PaginationResponse[dto.ResponseSummary], error) {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()

	const cols = `r.id, r.form_id, r.version_id, r.answers, r.started_at, r.submitted_at, r.deleted_at`

	limit := min(params.Limit, 100)
	if limit < 1 {
		limit = 20
	}
	page := max(params.Page, 1)

	order := "DESC"
	if strings.EqualFold(params.Order, "asc") {
		order = "ASC"
	}
	sort := "r.submitted_at"
	if trashed {
		sort = "r.deleted_at"
	}
	switch params.Sort {
	case "started_at", "submitted_at", "deleted_at":
		sort = "r." + params.Sort
	}

	var args []any
	arg := func(v any) string {
		args = append(args, v)
		return "$" + strconv.Itoa(len(args))
	}

	where := ` FROM responses r JOIN forms f ON f.id = r.form_id
		WHERE f.workspace_id = ` + arg(workspaceId) + `
		AND f.deleted_at IS NULL`
	if trashed {
		where += ` AND r.deleted_at IS NOT NULL`
	} else {
		where += ` AND r.deleted_at IS NULL`
	}
	if params.FormId != "" {
		where += ` AND r.form_id = ` + arg(params.FormId) + `::uuid`
	}
	if params.VersionId != "" {
		where += ` AND r.version_id = ` + arg(params.VersionId) + `::uuid`
	}

	whereArgs := slices.Clone(args)
	listSQL := `SELECT ` + cols + where +
		` ORDER BY ` + sort + ` ` + order + `, r.id LIMIT ` + arg(limit) + ` OFFSET ` + arg((page-1)*limit)

	var responses []dto.ResponseSummary
	var total int64
	grp, gctx := errgroup.WithContext(ctx)

	grp.Go(func() error {
		rows, err := r.pool.Query(gctx, listSQL, args...)
		if err != nil {
			return fmt.Errorf("Error listing responses: %w", err)
		}
		responses, err = pgx.CollectRows(rows, pgx.RowToStructByName[dto.ResponseSummary])
		if err != nil {
			return fmt.Errorf("Error reading responses: %w", err)
		}
		return nil
	})

	grp.Go(func() error {
		if err := r.pool.QueryRow(gctx, `SELECT COUNT(*)`+where, whereArgs...).Scan(&total); err != nil {
			return fmt.Errorf("Error counting responses: %w", err)
		}
		return nil
	})

	if err := grp.Wait(); err != nil {
		return dto.PaginationResponse[dto.ResponseSummary]{}, err
	}
	if responses == nil {
		responses = []dto.ResponseSummary{}
	}

	return dto.PaginationResponse[dto.ResponseSummary]{Data: responses, Limit: limit, Page: page, Total: total}, nil
}

func (r *ResponseRepository) Delete(parent context.Context, ids []uuid.UUID, workspaceId uuid.UUID) (int64, error) {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()

	tag, err := r.pool.Exec(ctx,
		`UPDATE responses r
		 SET deleted_at = now()
		 FROM forms f
		 WHERE r.form_id = f.id AND f.workspace_id = $1 AND r.id = ANY($2) AND r.deleted_at IS NULL`,
		workspaceId, ids)
	if err != nil {
		return 0, fmt.Errorf("Error deleting responses: %w", err)
	}
	return tag.RowsAffected(), nil
}

func (r *ResponseRepository) Restore(parent context.Context, ids []uuid.UUID, workspaceId uuid.UUID) (int64, error) {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()

	tag, err := r.pool.Exec(ctx,
		`UPDATE responses r
		 SET deleted_at = NULL
		 FROM forms f
		 WHERE r.form_id = f.id AND f.workspace_id = $1 AND f.deleted_at IS NULL
		 AND r.id = ANY($2) AND r.deleted_at IS NOT NULL`,
		workspaceId, ids)
	if err != nil {
		return 0, fmt.Errorf("Error restoring responses: %w", err)
	}
	return tag.RowsAffected(), nil
}

func (r *ResponseRepository) RestoreAll(parent context.Context, workspaceId uuid.UUID) (int64, error) {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()

	tag, err := r.pool.Exec(ctx,
		`UPDATE responses r
		 SET deleted_at = NULL
		 FROM forms f
		 WHERE r.form_id = f.id AND f.workspace_id = $1 AND f.deleted_at IS NULL
		 AND r.deleted_at IS NOT NULL`,
		workspaceId)
	if err != nil {
		return 0, fmt.Errorf("Error restoring responses: %w", err)
	}
	return tag.RowsAffected(), nil
}

func (r *ResponseRepository) Purge(parent context.Context, ids []uuid.UUID, workspaceId uuid.UUID) (int64, error) {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()

	tag, err := r.pool.Exec(ctx,
		`DELETE FROM responses r
		 USING forms f
		 WHERE r.form_id = f.id AND f.workspace_id = $1 AND f.deleted_at IS NULL
		 AND r.id = ANY($2) AND r.deleted_at IS NOT NULL`,
		workspaceId, ids)
	if err != nil {
		return 0, fmt.Errorf("Error purging responses: %w", err)
	}
	return tag.RowsAffected(), nil
}

func (r *ResponseRepository) PurgeAll(parent context.Context, workspaceId uuid.UUID) (int64, error) {
	ctx, cancel := context.WithTimeout(parent, 30*time.Second)
	defer cancel()

	tag, err := r.pool.Exec(ctx,
		`DELETE FROM responses r
		 USING forms f
		 WHERE r.form_id = f.id AND f.workspace_id = $1 AND f.deleted_at IS NULL
		 AND r.deleted_at IS NOT NULL`,
		workspaceId)
	if err != nil {
		return 0, fmt.Errorf("Error purging responses: %w", err)
	}
	return tag.RowsAffected(), nil
}

func (r *ResponseRepository) CountByForm(parent context.Context, formId uuid.UUID) (int64, error) {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()

	var count int64
	err := r.pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM responses WHERE form_id = $1 AND submitted_at IS NOT NULL AND deleted_at IS NULL`,
		formId).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("Error counting responses: %w", err)
	}
	return count, nil
}

func (r *ResponseRepository) FindDraft(parent context.Context, id uuid.UUID) (dto.ResponseDraft, error) {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()

	var d dto.ResponseDraft
	err := r.pool.QueryRow(ctx,
		`SELECT r.id, r.form_id, v.schema, r.submitted_at, f.status, f.closes_at, f.settings
		 FROM responses r
		 JOIN forms f ON f.id = r.form_id
		 JOIN form_versions v ON v.id = r.version_id
		 WHERE r.id = $1 AND f.deleted_at IS NULL AND r.deleted_at IS NULL`,
		id).Scan(&d.ID, &d.FormID, &d.Schema, &d.SubmittedAt, &d.FormStatus, &d.ClosesAt, &d.Settings)
	if errors.Is(err, pgx.ErrNoRows) {
		return dto.ResponseDraft{}, codes.ErrResponseNotFound
	}
	if err != nil {
		return dto.ResponseDraft{}, fmt.Errorf("Error finding response: %w", err)
	}
	return d, nil
}

func (r *ResponseRepository) SaveAnswers(parent context.Context, id uuid.UUID, answers json.RawMessage) (bool, error) {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()

	var started bool

	err := r.pool.QueryRow(ctx, `UPDATE responses r
		SET answers = $2
		FROM (SELECT answers FROM responses WHERE id = $1 FOR UPDATE) prev
		WHERE r.id = $1 AND r.submitted_at IS NULL
		RETURNING prev.answers = '{}'::jsonb AND r.answers <> '{}'::jsonb`, id, answers).Scan(&started)

	if errors.Is(err, pgx.ErrNoRows) {
		return false, codes.ErrResponseSubmitted
	}
	if err != nil {
		return false, fmt.Errorf("Error saving answers: %w", err)
	}

	return started, nil
}

func (r *ResponseRepository) Submit(parent context.Context, id uuid.UUID, answers json.RawMessage, meta json.RawMessage, guard dto.SubmitGuard) (time.Time, error) {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return time.Time{}, fmt.Errorf("Error starting transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	if err := checkSubmitGuard(ctx, tx, guard); err != nil {
		return time.Time{}, err
	}

	var submittedAt time.Time
	err = tx.QueryRow(ctx,
		`UPDATE responses
		 SET answers = $2,
		     meta = meta || $3::jsonb || jsonb_build_object(
		         'duration_ms', (extract(epoch FROM now() - started_at) * 1000)::bigint),
		     submitted_at = now()
		 WHERE id = $1 AND submitted_at IS NULL
		 RETURNING submitted_at`,
		id, answers, meta).Scan(&submittedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return time.Time{}, codes.ErrResponseSubmitted
	}
	if err != nil {
		return time.Time{}, fmt.Errorf("Error submitting response: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return time.Time{}, fmt.Errorf("Error committing transaction: %w", err)
	}
	return submittedAt, nil
}

func (r *ResponseRepository) ListForExport(parent context.Context, formId uuid.UUID) ([]dto.ResponseSummary, error) {
	ctx, cancel := context.WithTimeout(parent, 60*time.Second)
	defer cancel()

	rows, err := r.pool.Query(ctx,
		`SELECT id, form_id, version_id, answers, started_at, submitted_at, deleted_at
		 FROM responses
		 WHERE form_id = $1 AND submitted_at IS NOT NULL AND deleted_at IS NULL
		 ORDER BY submitted_at ASC, id`,
		formId)
	if err != nil {
		return nil, fmt.Errorf("Error listing responses for export: %w", err)
	}
	responses, err := pgx.CollectRows(rows, pgx.RowToStructByName[dto.ResponseSummary])
	if err != nil {
		return nil, fmt.Errorf("Error reading responses for export: %w", err)
	}
	return responses, nil
}
