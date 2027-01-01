package repositories

import (
	"context"
	"encoding/json"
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

const importTimeout = 60 * time.Second

type ResponseImportRepository struct {
	pool *pgxpool.Pool
}

func NewResponseImportRepository(pool *pgxpool.Pool) *ResponseImportRepository {
	return &ResponseImportRepository{pool: pool}
}

type PublishedForm struct {
	FormID    uuid.UUID
	VersionID uuid.UUID
	Schema    json.RawMessage
	Settings  json.RawMessage
}

type NewImport struct {
	WorkspaceID uuid.UUID
	UserID      uuid.UUID
	FileName    string
	Rows        []dto.ImportRow
}

type NewImportForm struct {
	PublicID   string
	Title      string
	FieldCount int
	Schema     json.RawMessage
}

func (r *ResponseImportRepository) FindPublished(parent context.Context, formId, workspaceId uuid.UUID) (PublishedForm, error) {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()

	form := PublishedForm{FormID: formId}
	var versionId *uuid.UUID
	err := r.pool.QueryRow(ctx,
		`SELECT v.id, v.schema, f.settings
		 FROM forms f
		 LEFT JOIN form_versions v ON v.id = f.published_version_id
		 WHERE f.id = $1 AND f.workspace_id = $2 AND f.deleted_at IS NULL`,
		formId, workspaceId).Scan(&versionId, &form.Schema, &form.Settings)
	if errors.Is(err, pgx.ErrNoRows) {
		return form, codes.ErrFormNotFound
	}
	if err != nil {
		return form, fmt.Errorf("Error finding published form: %w", err)
	}
	if versionId == nil {
		return form, codes.ErrFormNotPublished
	}
	form.VersionID = *versionId
	return form, nil
}

func (r *ResponseImportRepository) Import(parent context.Context, form PublishedForm, data NewImport) (dto.ImportResult, error) {
	ctx, cancel := context.WithTimeout(parent, importTimeout)
	defer cancel()

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return dto.ImportResult{}, err
	}
	defer tx.Rollback(ctx)

	var locked bool
	err = tx.QueryRow(ctx,
		`SELECT true FROM forms WHERE id = $1 AND workspace_id = $2 AND deleted_at IS NULL FOR UPDATE`,
		form.FormID, data.WorkspaceID).Scan(&locked)
	if errors.Is(err, pgx.ErrNoRows) {
		return dto.ImportResult{}, codes.ErrFormNotFound
	}
	if err != nil {
		return dto.ImportResult{}, fmt.Errorf("Error locking form: %w", err)
	}

	result, err := insertImport(ctx, tx, form.FormID, form.VersionID, data)
	if err != nil {
		return dto.ImportResult{}, err
	}
	return result, tx.Commit(ctx)
}

func (r *ResponseImportRepository) ImportAsForm(parent context.Context, form NewImportForm, data NewImport) (dto.ImportResult, error) {
	ctx, cancel := context.WithTimeout(parent, importTimeout)
	defer cancel()

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return dto.ImportResult{}, err
	}
	defer tx.Rollback(ctx)

	formId, versionId, err := insertImportForm(ctx, tx, form, data)
	if err != nil {
		return dto.ImportResult{}, err
	}
	result, err := insertImport(ctx, tx, formId, versionId, data)
	if err != nil {
		return dto.ImportResult{}, err
	}
	return result, tx.Commit(ctx)
}

func insertImportForm(ctx context.Context, tx pgx.Tx, form NewImportForm, data NewImport) (uuid.UUID, uuid.UUID, error) {
	var formId, versionId uuid.UUID
	err := tx.QueryRow(ctx,
		`INSERT INTO forms (workspace_id, public_id, title, field_count, draft, created_by, updated_by)
		 VALUES ($1, $2, $3, $4, $5, $6, $6) RETURNING id`,
		data.WorkspaceID, form.PublicID, form.Title, form.FieldCount, form.Schema, data.UserID).Scan(&formId)

	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == pgerrcode.UniqueViolation {
		return formId, versionId, codes.ErrPublicIdExists
	}
	if err != nil {
		return formId, versionId, fmt.Errorf("Error creating imported form: %w", err)
	}

	err = tx.QueryRow(ctx,
		`INSERT INTO form_versions (form_id, version, schema, published_by) VALUES ($1, 1, $2, $3) RETURNING id`,
		formId, form.Schema, data.UserID).Scan(&versionId)
	if err != nil {
		return formId, versionId, fmt.Errorf("Error creating imported form version: %w", err)
	}

	_, err = tx.Exec(ctx,
		`UPDATE forms SET status = 'closed', published_version_id = $2, published_at = now() WHERE id = $1`,
		formId, versionId)
	if err != nil {
		return formId, versionId, fmt.Errorf("Error publishing imported form: %w", err)
	}
	return formId, versionId, nil
}

func insertImport(ctx context.Context, tx pgx.Tx, formId, versionId uuid.UUID, data NewImport) (dto.ImportResult, error) {
	result := dto.ImportResult{FormID: formId}

	fresh, err := withoutDuplicates(ctx, tx, formId, data.Rows)
	if err != nil {
		return result, err
	}
	result.Imported = len(fresh)
	result.Duplicates = len(data.Rows) - len(fresh)
	if len(fresh) == 0 {
		return result, nil
	}

	var importId uuid.UUID
	err = tx.QueryRow(ctx,
		`INSERT INTO response_imports (form_id, file_name, created_by) VALUES ($1, $2, $3) RETURNING id`,
		formId, data.FileName, data.UserID).Scan(&importId)
	if err != nil {
		return result, fmt.Errorf("Error creating import: %w", err)
	}
	result.ImportID = &importId

	meta := json.RawMessage(`{"source":"import"}`)
	_, err = tx.CopyFrom(ctx, pgx.Identifier{"responses"},
		[]string{"form_id", "version_id", "answers", "meta", "score", "max_score", "started_at", "submitted_at", "import_id", "import_hash"},
		pgx.CopyFromSlice(len(fresh), func(i int) ([]any, error) {
			row := fresh[i]
			var score, maxScore *float64
			if row.Score != nil {
				score, maxScore = &row.Score.Score, &row.Score.Max
			}
			return []any{formId, versionId, row.Answers, meta, score, maxScore, row.SubmittedAt, row.SubmittedAt, importId, row.Hash}, nil
		}))
	if err != nil {
		return result, fmt.Errorf("Error importing responses: %w", err)
	}
	return result, nil
}

func withoutDuplicates(ctx context.Context, tx pgx.Tx, formId uuid.UUID, rows []dto.ImportRow) ([]dto.ImportRow, error) {
	hashes := make([]string, len(rows))
	for i, row := range rows {
		hashes[i] = row.Hash
	}
	found, err := tx.Query(ctx,
		`SELECT import_hash FROM responses WHERE form_id = $1 AND import_hash = ANY($2) AND deleted_at IS NULL`,
		formId, hashes)
	if err != nil {
		return nil, fmt.Errorf("Error finding imported responses: %w", err)
	}
	existing, err := pgx.CollectRows(found, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("Error reading imported responses: %w", err)
	}

	known := make(map[string]bool, len(existing))
	for _, hash := range existing {
		known[hash] = true
	}
	fresh := make([]dto.ImportRow, 0, len(rows))
	for _, row := range rows {
		if !known[row.Hash] {
			fresh = append(fresh, row)
		}
	}
	return fresh, nil
}

func (r *ResponseImportRepository) List(parent context.Context, formId, workspaceId uuid.UUID) ([]model.ResponseImport, error) {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()

	rows, err := r.pool.Query(ctx,
		`SELECT i.id, i.form_id, i.file_name, i.created_by, i.created_at,
		        (SELECT count(*) FROM responses r WHERE r.import_id = i.id AND r.deleted_at IS NULL) AS responses
		 FROM response_imports i
		 JOIN forms f ON f.id = i.form_id
		 WHERE i.form_id = $1 AND f.workspace_id = $2 AND f.deleted_at IS NULL
		 ORDER BY i.created_at DESC, i.id
		 LIMIT 100`,
		formId, workspaceId)
	if err != nil {
		return nil, fmt.Errorf("Error listing imports: %w", err)
	}
	imports, err := pgx.CollectRows(rows, pgx.RowToStructByName[model.ResponseImport])
	if err != nil {
		return nil, fmt.Errorf("Error reading imports: %w", err)
	}
	if imports == nil {
		imports = []model.ResponseImport{}
	}
	return imports, nil
}

func (r *ResponseImportRepository) Undo(parent context.Context, id, formId, workspaceId uuid.UUID) (int64, error) {
	ctx, cancel := context.WithTimeout(parent, 30*time.Second)
	defer cancel()

	var exists bool
	err := r.pool.QueryRow(ctx,
		`SELECT EXISTS (
			SELECT 1 FROM response_imports i JOIN forms f ON f.id = i.form_id
			WHERE i.id = $1 AND i.form_id = $2 AND f.workspace_id = $3 AND f.deleted_at IS NULL
		 )`,
		id, formId, workspaceId).Scan(&exists)
	if err != nil {
		return 0, fmt.Errorf("Error finding import: %w", err)
	}
	if !exists {
		return 0, codes.ErrImportNotFound
	}

	tag, err := r.pool.Exec(ctx,
		`UPDATE responses SET deleted_at = now() WHERE import_id = $1 AND deleted_at IS NULL`, id)
	if err != nil {
		return 0, fmt.Errorf("Error undoing import: %w", err)
	}
	return tag.RowsAffected(), nil
}
