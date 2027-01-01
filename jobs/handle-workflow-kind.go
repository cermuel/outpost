package jobs

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"time"
	"uuid"

	"github.com/cermuel/outpost/dto"
	"github.com/cermuel/outpost/helpers"
	"github.com/cermuel/outpost/model"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
)

func (w *AdvanceWorkflowRunWorker) loadAnswers(ctx context.Context, responseId uuid.UUID) (map[string]any, error) {
	var answers json.RawMessage

	err := w.pool.QueryRow(ctx, `SELECT answers FROM responses WHERE id = $1`, responseId).Scan(&answers)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, permanentError{"Response not found"}
	}
	if err != nil {
		return nil, fmt.Errorf("Error getting response: %w", err)
	}

	answerMap := map[string]any{}
	if err := json.Unmarshal(answers, &answerMap); err != nil {
		return nil, permanentError{fmt.Sprintf("Invalid answers: %s", err)}
	}

	return answerMap, nil
}

func (w *AdvanceWorkflowRunWorker) loadRecall(ctx context.Context, responseId uuid.UUID) (map[string]any, helpers.Recall, error) {
	answers, err := w.loadAnswers(ctx, responseId)
	if err != nil {
		return nil, helpers.Recall{}, err
	}

	var schema json.RawMessage
	var score *float64

	err = w.pool.QueryRow(ctx, `SELECT v.schema, r.score
		FROM responses r
		JOIN form_versions v ON v.id = r.version_id
		WHERE r.id = $1`, responseId).Scan(&schema, &score)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, helpers.Recall{}, permanentError{"Response not found"}
	}
	if err != nil {
		return nil, helpers.Recall{}, fmt.Errorf("Error getting response form: %w", err)
	}

	return answers, helpers.NewRecall(schema, answers, score), nil
}

func (w *AdvanceWorkflowRunWorker) conditionNode(ctx context.Context, run model.WorkflowRun, node dto.WorkflowNode) (model.Port, error) {
	var config dto.ConditionConfig
	if err := json.Unmarshal(node.Config, &config); err != nil {
		return "", permanentError{fmt.Sprintf("Invalid condition config: %s", err)}
	}

	if config.FieldID == "" {
		return "", permanentError{"Condition has no question"}
	}

	answers, err := w.loadAnswers(ctx, run.ResponseID)
	if err != nil {
		return "", err
	}

	if helpers.MatchCondition(answers[config.FieldID], config.Operator, config.Value) {
		return model.PortYes, nil
	}

	return model.PortNo, nil
}

func (w *AdvanceWorkflowRunWorker) waitNode(ctx context.Context, run model.WorkflowRun, node dto.WorkflowNode) error {
	var config dto.WaitConfig
	if err := json.Unmarshal(node.Config, &config); err != nil {
		return permanentError{fmt.Sprintf("Invalid wait config: %s", err)}
	}

	duration, ok := helpers.WaitDuration(config.Amount, config.Unit)
	if !ok {
		return permanentError{"Invalid wait duration"}
	}

	var startedAt time.Time
	err := w.pool.QueryRow(ctx, `SELECT started_at FROM workflow_run_steps WHERE workflow_run_id = $1 AND node_id = $2`, run.ID, node.ID).Scan(&startedAt)
	if err != nil {
		return fmt.Errorf("Error getting wait step: %w", err)
	}

	return w.pauseRun(ctx, run, node, startedAt.Add(duration))
}

func (w *AdvanceWorkflowRunWorker) pauseRun(ctx context.Context, run model.WorkflowRun, node dto.WorkflowNode, resumeAt time.Time) error {
	tx, err := w.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	_, err = tx.Exec(ctx, `UPDATE workflow_runs SET status = 'waiting', node_id = $2, resume_at = $3 WHERE id = $1`, run.ID, node.ID, resumeAt)
	if err != nil {
		return fmt.Errorf("Error pausing workflow run: %w", err)
	}

	client := river.ClientFromContext[pgx.Tx](ctx)

	_, err = client.InsertTx(ctx, tx, AdvanceWorkflowRunArgs{RunId: run.ID}, &river.InsertOpts{ScheduledAt: resumeAt})
	if err != nil {
		return fmt.Errorf("Error scheduling workflow run: %w", err)
	}

	return tx.Commit(ctx)
}

var webhookClient = &http.Client{
	Timeout: 10 * time.Second,
	Transport: &http.Transport{
		Proxy:       nil,
		DialContext: (&net.Dialer{Timeout: 5 * time.Second, Control: helpers.BlockPrivateDial}).DialContext,
	},
}

type webhookPayload struct {
	WorkflowID  uuid.UUID       `json:"workflow_id"`
	RunID       uuid.UUID       `json:"run_id"`
	FormID      uuid.UUID       `json:"form_id"`
	ResponseID  uuid.UUID       `json:"response_id"`
	Answers     json.RawMessage `json:"answers"`
	SubmittedAt *time.Time      `json:"submitted_at"`
	SentAt      time.Time       `json:"sent_at"`
}

func (w *AdvanceWorkflowRunWorker) webhookNode(ctx context.Context, run model.WorkflowRun, node dto.WorkflowNode) error {
	var config dto.WebhookConfig
	if err := json.Unmarshal(node.Config, &config); err != nil {
		return permanentError{fmt.Sprintf("Invalid webhook config: %s", err)}
	}

	target, ok := helpers.WebhookURL(config.URL)
	if !ok {
		return permanentError{"Invalid webhook URL"}
	}

	payload, secret, err := w.loadWebhookPayload(ctx, run)
	if err != nil {
		return err
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return permanentError{fmt.Sprintf("Error building webhook body: %s", err)}
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, bytes.NewReader(body))
	if err != nil {
		return permanentError{fmt.Sprintf("Error building webhook request: %s", err)}
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Outpost-Webhooks")
	req.Header.Set("Idempotency-Key", run.ID.String()+":"+node.ID)

	if secret != nil && *secret != "" {
		req.Header.Set("X-Outpost-Signature", helpers.SignWebhook(*secret, body))
	}

	res, err := webhookClient.Do(req)
	if errors.Is(err, helpers.ErrBlockedAddress) {
		return permanentError{"Webhook address is not allowed"}
	}
	if err != nil {
		return fmt.Errorf("Error calling webhook: %w", err)
	}
	defer res.Body.Close()

	return webhookStatusError(res.StatusCode)
}

func (w *AdvanceWorkflowRunWorker) loadWebhookPayload(ctx context.Context, run model.WorkflowRun) (webhookPayload, *string, error) {
	payload := webhookPayload{
		WorkflowID: run.WorkflowID,
		RunID:      run.ID,
		ResponseID: run.ResponseID,
		SentAt:     time.Now().UTC(),
	}

	var secret *string

	err := w.pool.QueryRow(ctx, `SELECT r.form_id, r.answers, r.submitted_at, wf.webhook_secret
		FROM responses r
		JOIN workflows wf ON wf.id = $2
		WHERE r.id = $1`, run.ResponseID, run.WorkflowID).Scan(&payload.FormID, &payload.Answers, &payload.SubmittedAt, &secret)

	if errors.Is(err, pgx.ErrNoRows) {
		return payload, nil, permanentError{"Response not found"}
	}
	if err != nil {
		return payload, nil, fmt.Errorf("Error getting webhook data: %w", err)
	}

	return payload, secret, nil
}

func webhookStatusError(status int) error {
	switch {
	case status >= 200 && status < 300:
		return nil
	case status == http.StatusTooManyRequests || status >= 500:
		return fmt.Errorf("Webhook returned %d", status)
	default:
		return permanentError{fmt.Sprintf("Webhook returned %d", status)}
	}
}
