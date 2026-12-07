package jobs

import (
	"context"
	"errors"
	"log"
	"uuid"

	"github.com/cermuel/outpost/model"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
)

type StartWorkflowRunArgs struct {
	Event      model.WorkflowTrigger `json:"trigger"`
	ResponseId uuid.UUID             `json:"response_id"`
	FormId     uuid.UUID             `json:"form_id"`
}

func (StartWorkflowRunArgs) Kind() string {
	return "start-workflow-run"
}

func (StartWorkflowRunArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{
		MaxAttempts: 3,
		UniqueOpts:  river.UniqueOpts{ByArgs: true},
	}
}

type StartWorkflowRunWorker struct {
	river.WorkerDefaults[StartWorkflowRunArgs]
	pool *pgxpool.Pool
}

type Workflow struct {
	ID              uuid.UUID `db:"id" json:"id"`
	ActiveVersionID uuid.UUID `db:"active_version_id" json:"active_version_id"`
}

func (w *StartWorkflowRunWorker) Work(ctx context.Context, job *river.Job[StartWorkflowRunArgs]) error {

	rows, _ := w.pool.Query(ctx, `SELECT id, active_version_id FROM workflows WHERE form_id = $1 AND trigger = $2 AND enabled = true AND deleted_at IS NULL AND active_version_id IS NOT NULL`, job.Args.FormId, job.Args.Event)

	workflows, workflowsErr := pgx.CollectRows(rows, pgx.RowToStructByName[Workflow])

	if workflowsErr != nil {
		log.Printf("Error getting workflows: %s", workflowsErr)
		return workflowsErr
	}

	var paid bool

	err := w.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM forms f JOIN workspaces w ON w.id = f.workspace_id WHERE f.id = $1 AND w.plan IN ('pro', 'max', 'custom'))`, job.Args.FormId).Scan(&paid)

	if err != nil {
		log.Printf("Error getting workspace plan: %s", err)
		return err
	}

	if !paid {
		log.Printf("Workspace is on the free plan")
		return nil
	}
	client := river.ClientFromContext[pgx.Tx](ctx)

	for _, workflow := range workflows {
		tx, txErr := w.pool.Begin(ctx)
		if txErr != nil {
			return txErr
		}
		var runId uuid.UUID

		err := tx.QueryRow(ctx, `INSERT INTO workflow_runs (workflow_id, response_id, version_id) VALUES ($1, $2, $3) ON CONFLICT (response_id, workflow_id) DO NOTHING RETURNING id`, workflow.ID, job.Args.ResponseId, workflow.ActiveVersionID).Scan(&runId)

		if errors.Is(err, pgx.ErrNoRows) {
			tx.Rollback(ctx)
			continue
		}

		if err != nil {
			tx.Rollback(ctx)
			log.Printf("Error creating workflow run: %s", err)
			return err
		}

		_, advanceErr := client.InsertTx(ctx, tx, AdvanceWorkflowRunArgs{RunId: runId}, nil)
		if advanceErr != nil {
			tx.Rollback(ctx)
			log.Printf("Error queueing advance job: %s", advanceErr)
			return advanceErr
		}

		commitErr := tx.Commit(ctx)
		if commitErr != nil {
			return commitErr
		}

	}

	return nil
}
