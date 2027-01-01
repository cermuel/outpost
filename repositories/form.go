package repositories

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"slices"
	"strconv"
	"strings"
	"time"
	"uuid"

	"github.com/cermuel/outpost/cache"
	"github.com/cermuel/outpost/codes"
	"github.com/cermuel/outpost/dto"
	"github.com/cermuel/outpost/helpers"
	"github.com/cermuel/outpost/model"
	"github.com/jackc/pgerrcode"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"golang.org/x/sync/errgroup"
)

type FormRepository struct {
	pool        *pgxpool.Pool
	redisClient *redis.Client
}

func NewFormRepository(pool *pgxpool.Pool, redisClient *redis.Client) *FormRepository {
	return &FormRepository{pool: pool, redisClient: redisClient}
}

const formSummaryColumns = `id, public_id, title, field_count, status, created_by, created_at, updated_at, published_at, opens_at, closes_at, deleted_at`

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

	form.HasPassword = form.PasswordHash != nil
	return form, nil
}

func (fr *FormRepository) PublishForm(parent context.Context, id uuid.UUID, workspaceId uuid.UUID, userId uuid.UUID, check func(json.RawMessage) string) (int, error) {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()

	tx, err := fr.pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("Error creating transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	var draft json.RawMessage
	var publicId string
	err = tx.QueryRow(ctx,
		`SELECT draft, public_id FROM forms WHERE id = $1 AND workspace_id = $2 AND deleted_at IS NULL FOR UPDATE`,
		id, workspaceId).Scan(&draft, &publicId)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, codes.ErrFormNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("Error loading form for publish: %w", err)
	}
	if reason := check(draft); reason != "" {
		return 0, &codes.FormInvalidError{Reason: reason}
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
		return 0, err
	}
	err = cache.Delete(fr.redisClient, ctx, "form-public-"+publicId)
	if err != nil {
		log.Printf("Error invalidating cache")
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("Error committing transaction: %w", err)
	}

	return version, nil
}

func (fr *FormRepository) FindByPublicId(parent context.Context, publicId string) (dto.PublicForm, error) {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()

	return cache.GetOrSet(fr.redisClient, ctx, "form-public-"+publicId, time.Hour*1,
		func() (dto.PublicForm, error) {
			var form dto.PublicForm
			err := fr.pool.QueryRow(ctx,
				`SELECT f.id, v.id, f.public_id, f.title, f.status, f.settings, f.opens_at, f.closes_at, f.password_hash,
		        v.schema, v.version,
		        w.name, w.logo, w.color
		 FROM forms f
		 JOIN form_versions v ON v.id = f.published_version_id
		 JOIN workspaces w ON w.id = f.workspace_id
		 WHERE f.public_id = $1 AND f.deleted_at IS NULL`,
				publicId).Scan(
				&form.FormID, &form.VersionID, &form.PublicID, &form.Title, &form.Status, &form.Settings, &form.OpensAt, &form.ClosesAt, &form.PasswordHash,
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
		},
	)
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
		AND strpos(lower(title), lower(` + addArg(search) + `::text)) > 0`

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
	var publicId string
	err := fr.pool.QueryRow(ctx,
		`UPDATE forms
		 SET settings = $1, closes_at = $2, opens_at = $7, updated_by = $3,
		     status = CASE WHEN $4::form_status IS NULL OR status = 'draft' THEN status ELSE $4::form_status END
		 WHERE id = $5 AND workspace_id = $6 AND deleted_at IS NULL
		 RETURNING status, opens_at, closes_at, public_id`,
		payload.Settings, payload.ClosesAt, userId, payload.Status, id, workspaceId, payload.OpensAt).Scan(&result.Status, &result.OpensAt, &result.ClosesAt, &publicId)
	if errors.Is(err, pgx.ErrNoRows) {
		return result, codes.ErrFormNotFound
	}
	if err != nil {
		return result, fmt.Errorf("Error updating form settings: %w", err)
	}
	err = cache.Delete(fr.redisClient, ctx, "form-public-"+publicId)
	if err != nil {
		log.Printf("Error invalidating cache")
	}
	return result, nil
}

func (fr *FormRepository) UpdatePassword(parent context.Context, id, workspaceId, userId uuid.UUID, hash *string) error {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()

	var publicId string
	err := fr.pool.QueryRow(ctx,
		`UPDATE forms SET password_hash = $1, updated_by = $2
		 WHERE id = $3 AND workspace_id = $4 AND deleted_at IS NULL
		 RETURNING public_id`,
		hash, userId, id, workspaceId).Scan(&publicId)
	if errors.Is(err, pgx.ErrNoRows) {
		return codes.ErrFormNotFound
	}
	if err != nil {
		return fmt.Errorf("Error updating form password: %w", err)
	}
	if err := cache.Delete(fr.redisClient, ctx, "form-public-"+publicId); err != nil {
		return fmt.Errorf("Error invalidating cached form: %w", err)
	}
	return nil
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

func (fr *FormRepository) CountTrashed(parent context.Context, workspaceId uuid.UUID) (int, error) {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()

	var count int
	err := fr.pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM forms WHERE workspace_id = $1 AND deleted_at IS NOT NULL`,
		workspaceId).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("Error counting trashed forms: %w", err)
	}
	return count, nil
}

func (fr *FormRepository) RestoreAll(parent context.Context, workspaceId uuid.UUID) (int64, error) {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()

	tag, err := fr.pool.Exec(ctx,
		`UPDATE forms SET deleted_at = NULL WHERE workspace_id = $1 AND deleted_at IS NOT NULL`,
		workspaceId)
	if err != nil {
		return 0, fmt.Errorf("Error restoring forms: %w", err)
	}
	return tag.RowsAffected(), nil
}

func (fr *FormRepository) Purge(parent context.Context, id, workspaceId uuid.UUID) error {
	ctx, cancel := context.WithTimeout(parent, 30*time.Second)
	defer cancel()

	tag, err := fr.pool.Exec(ctx,
		`DELETE FROM forms WHERE id = $1 AND workspace_id = $2 AND deleted_at IS NOT NULL`,
		id, workspaceId)
	if err != nil {
		return fmt.Errorf("Error purging form: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return codes.ErrFormNotFound
	}
	return nil
}

func (fr *FormRepository) PurgeAll(parent context.Context, workspaceId uuid.UUID) (int64, error) {
	ctx, cancel := context.WithTimeout(parent, 30*time.Second)
	defer cancel()

	tag, err := fr.pool.Exec(ctx,
		`DELETE FROM forms WHERE workspace_id = $1 AND deleted_at IS NOT NULL`,
		workspaceId)
	if err != nil {
		return 0, fmt.Errorf("Error purging forms: %w", err)
	}
	return tag.RowsAffected(), nil
}

func (fr *FormRepository) GetAnalytics(parent context.Context, formId uuid.UUID, workspaceId uuid.UUID, payload dto.FormInsightPayload) (dto.FormInsightsResponse, error) {
	ctx, cancel := context.WithTimeout(parent, 15*time.Second)
	defer cancel()

	start, to, unit := helpers.InsightRange(payload.From)
	prevStart := start.Add(-to.Sub(start))

	insights := dto.FormInsightsResponse{
		Unit:      unit,
		From:      start,
		To:        to,
		Previous:  &dto.InsightsPrevious{},
		Breakdown: &dto.InsightsBreakdown{},
	}

	grp, gctx := errgroup.WithContext(ctx)

	grp.Go(func() error {
		var exists bool
		err := fr.pool.QueryRow(gctx,
			`SELECT EXISTS (SELECT 1 FROM forms WHERE id = $1 AND workspace_id = $2 AND deleted_at IS NULL)`,
			formId, workspaceId).Scan(&exists)
		if err != nil {
			return fmt.Errorf("Error checking form: %w", err)
		}
		if !exists {
			return codes.ErrFormNotFound
		}
		return nil
	})

	grp.Go(func() error {
		t, p := &insights.Totals, insights.Previous
		err := fr.pool.QueryRow(gctx,
			`SELECT
				count(*) FILTER (WHERE started_at >= $2),
				count(*) FILTER (WHERE started_at >= $2 AND answers <> '{}'::jsonb),
				count(*) FILTER (WHERE started_at >= $2 AND submitted_at IS NOT NULL),
				COALESCE(avg((meta->>'duration_ms')::bigint) FILTER (WHERE started_at >= $2 AND submitted_at IS NOT NULL), 0)::bigint,
				count(*) FILTER (WHERE started_at < $2),
				count(*) FILTER (WHERE started_at < $2 AND answers <> '{}'::jsonb),
				count(*) FILTER (WHERE started_at < $2 AND submitted_at IS NOT NULL)
			 FROM responses
			 WHERE form_id = $1 AND deleted_at IS NULL AND import_hash IS NULL AND started_at >= $4 AND started_at < $3`,
			formId, start, to, prevStart).Scan(
			&t.Visitors, &t.Started, &t.Completed, &t.AvgCompletionMs,
			&p.Visitors, &p.Started, &p.Completed,
		)
		if err != nil {
			return fmt.Errorf("Error getting insight totals: %w", err)
		}
		return nil
	})

	grp.Go(func() error {
		rows, err := fr.pool.Query(gctx,
			`WITH agg AS (
				SELECT date_trunc($4, started_at, 'UTC') AS bucket,
				       count(*) AS visitors,
				       count(*) FILTER (WHERE answers <> '{}'::jsonb) AS started,
				       count(*) FILTER (WHERE submitted_at IS NOT NULL) AS completed
				FROM responses
				WHERE form_id = $1 AND deleted_at IS NULL AND import_hash IS NULL AND started_at >= $2 AND started_at < $3
				GROUP BY 1
			)
			SELECT s, COALESCE(a.visitors, 0), COALESCE(a.started, 0), COALESCE(a.completed, 0)
			FROM generate_series(date_trunc($4, $2::timestamptz, 'UTC'), date_trunc($4, $3::timestamptz, 'UTC'), ('1 ' || $4)::interval) s
			LEFT JOIN agg a ON a.bucket = s
			ORDER BY s`,
			formId, start, to, unit)
		if err != nil {
			return fmt.Errorf("Error getting insight buckets: %w", err)
		}
		buckets, err := pgx.CollectRows(rows, pgx.RowToStructByPos[dto.InsightsBucket])
		if err != nil {
			return fmt.Errorf("Error reading insight buckets: %w", err)
		}
		if buckets == nil {
			buckets = []dto.InsightsBucket{}
		}
		insights.Buckets = buckets
		return nil
	})

	breakdowns := []struct {
		key  string
		dest *[]dto.BreakdownItem
	}{
		{"country", &insights.Breakdown.Countries},
		{"device", &insights.Breakdown.Devices},
		{"ref", &insights.Breakdown.Referrers},
		{"utm_source", &insights.Breakdown.Sources},
		{"utm_campaign", &insights.Breakdown.Campaigns},
	}
	for _, b := range breakdowns {
		grp.Go(func() error {
			items, err := fr.insightBreakdown(gctx, formId, b.key, start, to)
			if err != nil {
				return err
			}
			*b.dest = items
			return nil
		})
	}

	grp.Go(func() error {
		links, err := fr.insightLinks(gctx, formId, start, to)
		if err != nil {
			return err
		}
		insights.Breakdown.Links = links
		return nil
	})

	grp.Go(func() error {
		rows, err := fr.pool.Query(gctx,
			`SELECT fld.field->>'id', count(r.id)
			 FROM forms f
			 JOIN form_versions v ON v.id = f.published_version_id
			 CROSS JOIN LATERAL jsonb_array_elements(v.schema->'fields') WITH ORDINALITY AS fld(field, pos)
			 LEFT JOIN responses r ON r.form_id = f.id AND r.deleted_at IS NULL AND r.import_hash IS NULL
			      AND r.started_at >= $2 AND r.started_at < $3
			      AND r.answers ? (fld.field->>'id')
			 WHERE f.id = $1 AND fld.field->>'type' NOT IN `+helpers.NonQuestionTypesSQL+`
			 GROUP BY fld.field->>'id', fld.pos
			 ORDER BY fld.pos`,
			formId, start, to)
		if err != nil {
			return fmt.Errorf("Error getting field reach: %w", err)
		}
		fields, err := pgx.CollectRows(rows, pgx.RowToStructByPos[dto.FieldReach])
		if err != nil {
			return fmt.Errorf("Error reading field reach: %w", err)
		}
		if fields == nil {
			fields = []dto.FieldReach{}
		}
		insights.Breakdown.Fields = fields
		return nil
	})

	if err := grp.Wait(); err != nil {
		return dto.FormInsightsResponse{}, err
	}
	return insights, nil
}

func (fr *FormRepository) insightBreakdown(ctx context.Context, formId uuid.UUID, key string, start, to time.Time) ([]dto.BreakdownItem, error) {
	rows, err := fr.pool.Query(ctx,
		`SELECT COALESCE(NULLIF(meta->>$2, ''), 'unknown'), count(*)
		 FROM responses
		 WHERE form_id = $1 AND deleted_at IS NULL AND import_hash IS NULL AND started_at >= $3 AND started_at < $4
		 GROUP BY 1
		 ORDER BY 2 DESC, 1
		 LIMIT 10`,
		formId, key, start, to)
	if err != nil {
		return nil, fmt.Errorf("Error getting %s breakdown: %w", key, err)
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[dto.BreakdownItem])
	if err != nil {
		return nil, fmt.Errorf("Error reading %s breakdown: %w", key, err)
	}
	if items == nil {
		items = []dto.BreakdownItem{}
	}
	return items, nil
}

func (fr *FormRepository) GetFormVersion(parent context.Context, formId uuid.UUID, workspaceId uuid.UUID) (dto.PaginationResponse[model.FormVersion], error) {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()

	grp, gtxt := errgroup.WithContext(ctx)

	var total int64
	var versions []model.FormVersion

	grp.Go(func() error {
		rows, err := fr.pool.Query(gtxt, `SELECT v.id, v.form_id, v.version, v.schema, v.published_by, v.created_at
			 FROM form_versions v
			 JOIN forms f ON f.id = v.form_id
			 WHERE v.form_id = $1 AND f.workspace_id = $2
			 ORDER BY v.version DESC
			 LIMIT 100`, formId, workspaceId)
		if err != nil {
			return err
		}
		versions, err = pgx.CollectRows(rows, pgx.RowToStructByName[model.FormVersion])
		if err != nil {
			return err
		}
		return nil
	})

	grp.Go(func() error {
		err := fr.pool.QueryRow(gtxt,
			`SELECT COUNT(*) FROM form_versions v JOIN forms f ON f.id = v.form_id WHERE v.form_id = $1 AND f.workspace_id = $2`,
			formId, workspaceId,
		).Scan(&total)
		if err != nil {
			return fmt.Errorf("Error getting form count: %w", err)
		}
		return nil
	})

	if err := grp.Wait(); err != nil {
		return dto.PaginationResponse[model.FormVersion]{}, err
	}

	if versions == nil {
		versions = []model.FormVersion{}
	}
	return dto.PaginationResponse[model.FormVersion]{
		Data:  versions,
		Limit: 100,
		Page:  1,
		Total: total,
	}, nil
}
