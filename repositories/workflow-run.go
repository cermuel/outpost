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
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/sync/errgroup"
)

type WorkflowRunRepository struct {
	pool *pgxpool.Pool
}

func NewWorkflowRunRepository(pool *pgxpool.Pool) *WorkflowRunRepository {
	return &WorkflowRunRepository{pool: pool}
}

func (wr *WorkflowRunRepository) FailRun(parent context.Context, id uuid.UUID, errr string) error {
	ctx, cancel := context.WithTimeout(parent, 5*time.Second)
	defer cancel()

	tags, err := wr.pool.Exec(ctx, `UPDATE workflow_runs SET status = 'failed', error = $2, finished_at = now() WHERE id = $1`, id, errr)
	if err != nil {
		return err
	}
	if tags.RowsAffected() == 0 {
		return codes.ErrWorkflowRunNotFound
	}
	return nil
}

func (wr *WorkflowRunRepository) FinishRun(parent context.Context, id uuid.UUID) error {
	ctx, cancel := context.WithTimeout(parent, 5*time.Second)
	defer cancel()

	tags, err := wr.pool.Exec(ctx, `UPDATE workflow_runs SET status = 'done', finished_at = now() WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tags.RowsAffected() == 0 {
		return codes.ErrWorkflowRunNotFound
	}
	return nil
}

func (wr *WorkflowRunRepository) ResumeRun(parent context.Context, id uuid.UUID) error {
	ctx, cancel := context.WithTimeout(parent, 5*time.Second)
	defer cancel()

	_, err := wr.pool.Exec(ctx, `UPDATE workflow_runs SET status = 'running', resume_at = NULL WHERE id = $1 AND status = 'waiting'`, id)
	return err
}

func (wr *WorkflowRunRepository) FailRunAndSteps(parent context.Context, id uuid.UUID, errr string) error {
	ctx, cancel := context.WithTimeout(parent, 5*time.Second)
	defer cancel()

	tx, err := wr.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `UPDATE workflow_run_steps SET status = 'failed', error = $2, finished_at = now() WHERE workflow_run_id = $1 AND status = 'running'`, id, errr); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE workflow_runs SET status = 'failed', error = $2, finished_at = now(), resume_at = NULL WHERE id = $1 AND status IN ('running', 'waiting')`, id, errr); err != nil {
		return err
	}

	return tx.Commit(ctx)
}

// FindFailed returns what a failure notification needs. Returns
// ErrWorkflowRunNotFound when the run isn't failed.
func (wr *WorkflowRunRepository) FindFailed(parent context.Context, id uuid.UUID) (dto.FailedWorkflowRun, error) {
	ctx, cancel := context.WithTimeout(parent, 5*time.Second)
	defer cancel()

	row, _ := wr.pool.Query(ctx, `SELECT wr.id, wr.workflow_id, wr.response_id, w.workspace_id, w.form_id, w.name AS workflow_name, f.title AS form_title
		FROM workflow_runs wr
		JOIN workflows w ON w.id = wr.workflow_id
		JOIN forms f ON f.id = w.form_id
		WHERE wr.id = $1 AND wr.status = 'failed'`, id)

	run, err := pgx.CollectOneRow(row, pgx.RowToStructByName[dto.FailedWorkflowRun])
	if errors.Is(err, pgx.ErrNoRows) {
		return dto.FailedWorkflowRun{}, codes.ErrWorkflowRunNotFound
	}
	if err != nil {
		return dto.FailedWorkflowRun{}, fmt.Errorf("Error finding failed workflow run: %w", err)
	}
	return run, nil
}

func (wr *WorkflowRunRepository) CancelIfInactive(parent context.Context, id uuid.UUID) (bool, error) {
	ctx, cancel := context.WithTimeout(parent, 5*time.Second)
	defer cancel()

	tags, err := wr.pool.Exec(ctx, `UPDATE workflow_runs wr SET status = 'cancelled', finished_at = now(), resume_at = NULL
		FROM workflows w
		WHERE w.id = wr.workflow_id AND wr.id = $1 AND wr.status IN ('running', 'waiting')
		AND (NOT w.enabled OR w.deleted_at IS NOT NULL)`, id)
	if err != nil {
		return false, err
	}
	return tags.RowsAffected() > 0, nil
}

// runCols selects a dto.WorkflowRunSummary. Expects workflow_runs as wr,
// workflows as w and workflow_versions as v.
const runCols = `wr.id, wr.workflow_id, wr.response_id, wr.version_id, v.version, wr.status, wr.node_id, wr.error, wr.started_at, wr.finished_at, wr.resume_at`

const runFrom = `
	FROM workflow_runs wr
	JOIN workflows w ON w.id = wr.workflow_id
	JOIN workflow_versions v ON v.id = wr.version_id`

func (wr *WorkflowRunRepository) FindByWorkflow(parent context.Context, workflowId uuid.UUID, formId uuid.UUID, workspaceId uuid.UUID, params dto.WorkflowRunListPayload) (dto.PaginationResponse[dto.WorkflowRunSummary], error) {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()

	var zero dto.PaginationResponse[dto.WorkflowRunSummary]
	var runs []dto.WorkflowRunSummary
	var total int64

	limit := min(params.Limit, 100)
	if limit < 1 {
		limit = 20
	}
	page := max(params.Page, 1)

	order := "DESC"
	if params.Order == "ASC" {
		order = "ASC"
	}

	where := runFrom + `
		WHERE wr.workflow_id = $1 AND w.form_id = $2 AND w.workspace_id = $3 AND w.deleted_at IS NULL
		AND ($4::text = '' OR wr.status::text = $4)`

	query := `SELECT ` + runCols + where + `
		ORDER BY wr.started_at ` + order + `, wr.id
		LIMIT $5 OFFSET $6`

	grp, gctx := errgroup.WithContext(ctx)

	grp.Go(func() error {
		rows, err := wr.pool.Query(gctx, query, workflowId, formId, workspaceId, params.Status, limit, (page-1)*limit)
		if err != nil {
			return fmt.Errorf("listing workflow runs: %w", err)
		}

		runs, err = pgx.CollectRows(rows, pgx.RowToStructByName[dto.WorkflowRunSummary])
		if err != nil {
			return fmt.Errorf("reading workflow runs: %w", err)
		}
		return nil
	})

	grp.Go(func() error {
		if err := wr.pool.QueryRow(gctx, `SELECT COUNT(*) `+where, workflowId, formId, workspaceId, params.Status).Scan(&total); err != nil {
			return fmt.Errorf("counting workflow runs: %w", err)
		}
		return nil
	})

	if err := grp.Wait(); err != nil {
		return zero, err
	}

	if runs == nil {
		runs = []dto.WorkflowRunSummary{}
	}

	return dto.PaginationResponse[dto.WorkflowRunSummary]{
		Data:  runs,
		Limit: limit,
		Page:  page,
		Total: total,
	}, nil
}

func (wr *WorkflowRunRepository) FindById(parent context.Context, id uuid.UUID, workflowId uuid.UUID, formId uuid.UUID, workspaceId uuid.UUID) (dto.WorkflowRunDetail, error) {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()

	row, _ := wr.pool.Query(ctx, `SELECT `+runCols+runFrom+`
		WHERE wr.id = $1 AND wr.workflow_id = $2 AND w.form_id = $3 AND w.workspace_id = $4 AND w.deleted_at IS NULL`, id, workflowId, formId, workspaceId)

	run, err := pgx.CollectOneRow(row, pgx.RowToStructByName[dto.WorkflowRunSummary])
	if errors.Is(err, pgx.ErrNoRows) {
		return dto.WorkflowRunDetail{}, codes.ErrWorkflowRunNotFound
	}
	if err != nil {
		return dto.WorkflowRunDetail{}, fmt.Errorf("Error finding workflow run: %w", err)
	}

	rows, _ := wr.pool.Query(ctx, `SELECT * FROM workflow_run_steps WHERE workflow_run_id = $1 ORDER BY started_at, id`, id)
	steps, err := pgx.CollectRows(rows, pgx.RowToStructByName[model.WorkflowRunStep])
	if err != nil {
		return dto.WorkflowRunDetail{}, fmt.Errorf("Error getting workflow run steps: %w", err)
	}

	if steps == nil {
		steps = []model.WorkflowRunStep{}
	}

	return dto.WorkflowRunDetail{WorkflowRunSummary: run, Steps: steps}, nil
}

// Retry puts a failed run back to running and calls enqueue in the same
// transaction so the advance job is only queued if the reset commits.
// It resumes from the step that failed; finished steps are not repeated.
// Only failed runs can be retried.
func (wr *WorkflowRunRepository) Retry(parent context.Context, id uuid.UUID, workflowId uuid.UUID, formId uuid.UUID, workspaceId uuid.UUID, enqueue func(ctx context.Context, tx pgx.Tx) error) error {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()

	tx, err := wr.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var status model.WorkflowRunStatus
	var active bool

	err = tx.QueryRow(ctx, `SELECT wr.status, (w.enabled AND w.deleted_at IS NULL)
		FROM workflow_runs wr
		JOIN workflows w ON w.id = wr.workflow_id
		WHERE wr.id = $1 AND wr.workflow_id = $2 AND w.form_id = $3 AND w.workspace_id = $4
		FOR UPDATE OF wr`, id, workflowId, formId, workspaceId).Scan(&status, &active)

	if errors.Is(err, pgx.ErrNoRows) {
		return codes.ErrWorkflowRunNotFound
	}
	if err != nil {
		return fmt.Errorf("Error finding workflow run: %w", err)
	}

	switch status {
	case model.RunFailed:
	case model.RunRunning, model.RunWaiting:
		return codes.ErrWorkflowRunInProgress
	default:
		return codes.ErrWorkflowRunNotRetryable
	}

	if !active {
		return codes.ErrWorkflowInactive
	}

	if _, err := tx.Exec(ctx, `UPDATE workflow_runs SET status = 'running', error = NULL, finished_at = NULL, resume_at = NULL WHERE id = $1`, id); err != nil {
		return fmt.Errorf("Error retrying workflow run: %w", err)
	}

	if err := enqueue(ctx, tx); err != nil {
		return fmt.Errorf("Error queueing workflow run: %w", err)
	}

	return tx.Commit(ctx)
}
