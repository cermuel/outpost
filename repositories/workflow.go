package repositories

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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

type WorkflowRepository struct {
	pool *pgxpool.Pool
}

func NewWorkflowRepository(pool *pgxpool.Pool) *WorkflowRepository {
	return &WorkflowRepository{pool: pool}
}

func (wr *WorkflowRepository) Create(parent context.Context, userId uuid.UUID, workspaceId uuid.UUID, formId uuid.UUID, payload dto.CreateWorkflowPayload) (uuid.UUID, error) {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()

	var id uuid.UUID

	err := wr.pool.QueryRow(ctx, `INSERT INTO workflows (created_by, workspace_id, form_id, name, trigger) VALUES ($1, $2, $3, $4, $5) RETURNING id`, userId, workspaceId, formId, payload.Name, payload.Trigger).Scan(&id)

	if err != nil {
		return uuid.Nil(), fmt.Errorf("Error creating workflow: %w", err)
	}

	return id, nil
}

func (wr *WorkflowRepository) FindById(parent context.Context, id uuid.UUID, formId uuid.UUID, workspaceId uuid.UUID) (model.Workflow, error) {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()

	row, _ := wr.pool.Query(ctx, `SELECT * FROM workflows WHERE id = $1 AND form_id = $2 AND workspace_id = $3 AND deleted_at IS NULL`, id, formId, workspaceId)

	workflow, err := pgx.CollectOneRow(row, pgx.RowToStructByName[model.Workflow])

	if errors.Is(err, pgx.ErrNoRows) {
		return model.Workflow{}, codes.ErrWorkflowNotFound
	}

	if err != nil {
		return model.Workflow{}, fmt.Errorf("Error finding workflow: %w", err)
	}

	return workflow, nil
}

const summaryCols = `id, form_id, name, trigger, enabled, created_by, updated_by, created_at, updated_at`

func (wr *WorkflowRepository) FindByForm(parent context.Context, formId uuid.UUID, workspaceId uuid.UUID, params dto.PaginationPayload) (dto.PaginationResponse[dto.WorkflowSummary], error) {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()

	var zero dto.PaginationResponse[dto.WorkflowSummary]
	var workflows []dto.WorkflowSummary
	var total int64

	limit := min(params.Limit, 100)
	if limit < 1 {
		limit = 20
	}
	page := max(params.Page, 1)

	search := strings.TrimSpace(params.Search)

	from := `
		FROM workflows
		WHERE form_id = $1 AND workspace_id = $2 AND deleted_at IS NULL
		AND strpos(lower(name), lower($3::text)) > 0`

	query := `SELECT ` + summaryCols + from + `
		ORDER BY created_at DESC, id
		LIMIT $4 OFFSET $5`

	grp, gctx := errgroup.WithContext(ctx)

	grp.Go(func() error {
		rows, err := wr.pool.Query(gctx, query, formId, workspaceId, search, limit, (page-1)*limit)
		if err != nil {
			return fmt.Errorf("listing workflows: %w", err)
		}

		workflows, err = pgx.CollectRows(rows, pgx.RowToStructByName[dto.WorkflowSummary])
		if err != nil {
			return fmt.Errorf("reading workflows: %w", err)
		}
		return nil
	})

	grp.Go(func() error {
		if err := wr.pool.QueryRow(gctx, `SELECT COUNT(*) `+from, formId, workspaceId, search).Scan(&total); err != nil {
			return fmt.Errorf("counting workflows: %w", err)
		}
		return nil
	})

	if err := grp.Wait(); err != nil {
		return zero, err
	}

	if workflows == nil {
		workflows = []dto.WorkflowSummary{}
	}

	return dto.PaginationResponse[dto.WorkflowSummary]{
		Data:  workflows,
		Limit: limit,
		Page:  page,
		Total: total,
	}, nil
}

func (wr *WorkflowRepository) Update(parent context.Context, userId uuid.UUID, id uuid.UUID, formId uuid.UUID, workspaceId uuid.UUID, payload dto.UpdateWorkflowPayload) error {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()

	tag, err := wr.pool.Exec(ctx, `UPDATE workflows SET
		name = COALESCE($5, name),
		trigger = COALESCE($6, trigger),
		graph = COALESCE($7, graph),
		webhook_secret = COALESCE($8, webhook_secret),
		updated_by = $4,
		updated_at = now()
	WHERE id = $1 AND form_id = $2 AND workspace_id = $3 AND deleted_at IS NULL`, id, formId, workspaceId, userId, payload.Name, payload.Trigger, payload.Graph, payload.WebhookSecret)

	if err != nil {
		return fmt.Errorf("Error updating workflow: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return codes.ErrWorkflowNotFound
	}

	return nil
}

func (wr *WorkflowRepository) PublishWorkflow(parent context.Context, id uuid.UUID, workspaceId uuid.UUID, formId uuid.UUID, userId uuid.UUID) (uuid.UUID, error) {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()

	tx, err := wr.pool.Begin(ctx)
	if err != nil {
		return uuid.Nil(), fmt.Errorf("Error creating transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	var graph json.RawMessage
	var trigger model.WorkflowTrigger
	err = tx.QueryRow(ctx,
		`SELECT graph, trigger FROM workflows WHERE id = $1 AND workspace_id = $2 AND form_id = $3 AND deleted_at IS NULL FOR UPDATE`,
		id, workspaceId, formId).Scan(&graph, &trigger)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil(), codes.ErrWorkflowNotFound
	}
	if err != nil {
		return uuid.Nil(), fmt.Errorf("Error loading workflow for publish: %w", err)
	}
	if err := dto.ValidateGraph(graph, trigger, true); err != nil {
		return uuid.Nil(), err
	}

	var versionId uuid.UUID
	err = tx.QueryRow(ctx,
		`INSERT INTO workflow_versions (workflow_id, version, graph, published_by)
		 VALUES ($1, (SELECT COALESCE(MAX(version), 0) + 1 FROM workflow_versions WHERE workflow_id = $1), $2, $3)
		 RETURNING id`,
		id, graph, userId).Scan(&versionId)
	if err != nil {
		return uuid.Nil(), fmt.Errorf("Error creating workflow version: %w", err)
	}

	_, err = tx.Exec(ctx,
		`UPDATE workflows
		 SET active_version_id = $2, updated_by = $3, updated_at = now(), enabled = true
		 WHERE id = $1`,
		id, versionId, userId)
	if err != nil {
		return uuid.Nil(), fmt.Errorf("Error updating workflow for publish: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return uuid.Nil(), fmt.Errorf("Error committing transaction: %w", err)
	}
	return versionId, nil
}

func (wr *WorkflowRepository) Delete(parent context.Context, userId uuid.UUID, id uuid.UUID, formId uuid.UUID, workspaceId uuid.UUID) error {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()

	tag, err := wr.pool.Exec(ctx, `UPDATE workflows SET
		updated_by = $4,
		updated_at = now(),
		deleted_at = now()
	WHERE id = $1 AND form_id = $2 AND workspace_id = $3 AND deleted_at IS NULL`, id, formId, workspaceId, userId)

	if err != nil {
		return fmt.Errorf("Error deleting workflow: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return codes.ErrWorkflowNotFound
	}

	return nil
}
