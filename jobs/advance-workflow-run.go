package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"
	"uuid"

	"github.com/cermuel/outpost/dto"
	"github.com/cermuel/outpost/helpers"
	"github.com/cermuel/outpost/mail"
	"github.com/cermuel/outpost/model"
	"github.com/cermuel/outpost/repositories"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
)

type AdvanceWorkflowRunArgs struct {
	RunId uuid.UUID `json:"run_id"`
}

func (AdvanceWorkflowRunArgs) Kind() string {
	return "advance-workflow-run"
}

func (AdvanceWorkflowRunArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{
		MaxAttempts: 3,
	}
}

type AdvanceWorkflowRunWorker struct {
	river.WorkerDefaults[AdvanceWorkflowRunArgs]
	pool    *pgxpool.Pool
	runRepo *repositories.WorkflowRunRepository
	resend  *mail.ResendMailer
}

func (w *AdvanceWorkflowRunWorker) Work(ctx context.Context, job *river.Job[AdvanceWorkflowRunArgs]) error {
	err := w.advance(ctx, job)
	if err == nil || job.Attempt < job.MaxAttempts {
		return err
	}

	if failErr := w.runRepo.FailRunAndSteps(context.WithoutCancel(ctx), job.Args.RunId, err.Error()); failErr != nil {
		log.Printf("Error failing workflow run %s: %s", job.Args.RunId, failErr)
		return err
	}
	w.notifyFailed(ctx, job.Args.RunId)
	return err
}

func (w *AdvanceWorkflowRunWorker) advance(ctx context.Context, job *river.Job[AdvanceWorkflowRunArgs]) error {
	cancelled, err := w.runRepo.CancelIfInactive(ctx, job.Args.RunId)
	if err != nil {
		return err
	}
	if cancelled {
		log.Printf("Workflow run %s cancelled: workflow disabled or deleted", job.Args.RunId)
		return nil
	}

	row, _ := w.pool.Query(ctx, `SELECT wr.* FROM workflow_runs wr JOIN workflows w ON w.id = wr.workflow_id WHERE wr.id = $1 AND wr.status IN ('running', 'waiting') AND w.enabled = true AND w.deleted_at IS NULL`, job.Args.RunId)

	run, runErr := pgx.CollectOneRow(row, pgx.RowToStructByName[model.WorkflowRun])

	if errors.Is(runErr, pgx.ErrNoRows) {
		log.Printf("Workflow run not found/failed/cancelled or completed")
		return nil
	}
	if runErr != nil {
		log.Printf("Error getting workflow run: %s", runErr)
		return runErr
	}

	if run.Status == model.RunWaiting {
		if run.ResumeAt != nil && run.ResumeAt.After(time.Now()) {
			return nil
		}

		if err := w.runRepo.ResumeRun(ctx, run.ID); err != nil {
			return err
		}
	}

	var graph dto.WorkflowGraph
	graphErr := w.pool.QueryRow(ctx, `SELECT graph FROM workflow_versions WHERE id = $1`, run.VersionID).Scan(&graph)

	if errors.Is(graphErr, pgx.ErrNoRows) {
		log.Printf("Workflow graph not found")
		return nil
	}
	if graphErr != nil {
		log.Printf("Error getting workflow graph: %s", graphErr)
		return graphErr
	}

	var current string
	if run.NodeID != nil {
		current = *run.NodeID
	} else {
		trigger := helpers.Find(graph.Nodes, func(n dto.WorkflowNode) bool { return n.Kind == model.NodeTrigger })
		if trigger == nil {
			return w.failRun(ctx, run.ID, "trigger node not found")
		}
		current = trigger.ID
	}

	port := model.PortOut

	for {
		edge := helpers.Find(graph.Edges, func(e dto.WorkflowEdge) bool { return e.From == current && e.Port == port })
		if edge == nil {
			return w.runRepo.FinishRun(ctx, run.ID)
		}

		node := helpers.Find(graph.Nodes, func(n dto.WorkflowNode) bool { return n.ID == edge.To })
		if node == nil {
			return w.failRun(ctx, run.ID, "node not found")
		}

		next, stop, err := w.handleNode(ctx, run, *node)

		if err != nil {
			return err
		}

		current = node.ID
		port = next

		if stop {
			return nil
		}
	}

}

func (w *AdvanceWorkflowRunWorker) handleNode(ctx context.Context, run model.WorkflowRun, node dto.WorkflowNode) (model.Port, bool, error) {
	stepId, status, branch, err := w.startStep(ctx, run, node)
	if err != nil {
		return "", false, err
	}

	if status == model.StepDone || status == model.StepSkipped {
		if branch != nil {
			return *branch, false, nil
		}
		return model.PortOut, false, nil
	}

	port := model.PortOut
	stop := false

	switch node.Kind {
	case model.NodeEmail:
		err = w.emailNode(ctx, run, node)
	case model.NodeWebhook:
		err = w.webhookNode(ctx, run, node)
	case model.NodeCondition:
		port, err = w.conditionNode(ctx, run, node)
	case model.NodeWait:
		err = w.waitNode(ctx, run, node)
		stop = true
	default:
		err = permanentError{fmt.Sprintf("Unexpected node kind: %s", node.Kind)}
	}

	stepStatus := model.StepDone
	var perm permanentError

	switch {
	case errors.Is(err, errStepSkipped):
		stepStatus = model.StepSkipped
	case errors.As(err, &perm):
		return "", true, w.failStep(ctx, run.ID, stepId, perm.msg)
	case err != nil:
		return "", false, err
	}

	var stepBranch *model.Port
	if node.Kind == model.NodeCondition {
		stepBranch = &port
	}

	if err := w.finishStep(ctx, run, node, stepId, stepStatus, stepBranch); err != nil {
		return "", false, err
	}

	return port, stop, nil
}

func (w *AdvanceWorkflowRunWorker) startStep(ctx context.Context, run model.WorkflowRun, node dto.WorkflowNode) (uuid.UUID, model.WorkflowStepStatus, *model.Port, error) {
	var stepId uuid.UUID
	var status model.WorkflowStepStatus
	var branch *model.Port

	err := w.pool.QueryRow(ctx, `INSERT INTO workflow_run_steps (workflow_run_id, node_id, kind, status, attempts)
		VALUES ($1, $2, $3, 'running', 1)
		ON CONFLICT (workflow_run_id, node_id) DO UPDATE SET
			attempts = CASE WHEN workflow_run_steps.status IN ('done', 'skipped') THEN workflow_run_steps.attempts ELSE workflow_run_steps.attempts + 1 END,
			status = CASE WHEN workflow_run_steps.status IN ('done', 'skipped') THEN workflow_run_steps.status ELSE 'running' END
		RETURNING id, status, branch`, run.ID, node.ID, node.Kind).Scan(&stepId, &status, &branch)

	if err != nil {
		return uuid.Nil(), "", nil, fmt.Errorf("Error starting workflow step: %w", err)
	}

	return stepId, status, branch, nil
}

func (w *AdvanceWorkflowRunWorker) finishStep(ctx context.Context, run model.WorkflowRun, node dto.WorkflowNode, stepId uuid.UUID, status model.WorkflowStepStatus, branch *model.Port) error {
	tx, err := w.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	_, err = tx.Exec(ctx, `UPDATE workflow_run_steps SET status = $2, branch = $3, finished_at = now() WHERE id = $1`, stepId, status, branch)
	if err != nil {
		return fmt.Errorf("Error finishing workflow step: %w", err)
	}

	_, err = tx.Exec(ctx, `UPDATE workflow_runs SET node_id = $2 WHERE id = $1`, run.ID, node.ID)
	if err != nil {
		return fmt.Errorf("Error moving workflow run: %w", err)
	}

	return tx.Commit(ctx)
}

func (w *AdvanceWorkflowRunWorker) failRun(ctx context.Context, runId uuid.UUID, message string) error {
	if err := w.runRepo.FailRun(ctx, runId, message); err != nil {
		return err
	}
	w.notifyFailed(ctx, runId)
	return nil
}

func (w *AdvanceWorkflowRunWorker) failStep(ctx context.Context, runId uuid.UUID, stepId uuid.UUID, message string) error {
	tx, err := w.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `UPDATE workflow_run_steps SET status = 'failed', error = $2, finished_at = now() WHERE id = $1`, stepId, message); err != nil {
		return err
	}

	if _, err := tx.Exec(ctx, `UPDATE workflow_runs SET status = 'failed', error = $2, finished_at = now() WHERE id = $1`, runId, message); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return err
	}
	w.notifyFailed(ctx, runId)
	return nil
}

func (w *AdvanceWorkflowRunWorker) emailNode(ctx context.Context, run model.WorkflowRun, node dto.WorkflowNode) error {
	var config dto.EmailConfig
	if err := json.Unmarshal(node.Config, &config); err != nil {
		return permanentError{fmt.Sprintf("Invalid email config: %s", err)}
	}

	answerMap, recall, err := w.loadRecall(ctx, run.ResponseID)
	if err != nil {
		return err
	}

	var email string

	switch config.To {
	case "field":
		if value, ok := answerMap[config.FieldID].(string); ok {
			email = strings.TrimSpace(value)
		}
	case "address":
		email = strings.TrimSpace(config.Address)

	}

	if email == "" {
		return errStepSkipped
	}

	message := mail.Email{
		To:             email,
		Subject:        recall.Subject(config.Subject),
		IdempotencyKey: run.ID.String() + ":" + node.ID,
		SenderName:     config.From,
	}

	if config.Format == "html" {
		message.HTML = recall.HTML(config.HTML)
	} else {
		message.Text = recall.Text(config.Body)
	}

	if strings.TrimSpace(message.HTML+message.Text) == "" {
		return errStepSkipped
	}

	if err := w.resend.Send(ctx, message); err != nil {
		return fmt.Errorf("Error sending workflow email: %w", err)
	}

	return nil
}
