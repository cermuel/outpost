-- +goose NO TRANSACTION

-- +goose Up
ALTER TYPE workflow_run_step_status ADD VALUE IF NOT EXISTS 'running' BEFORE 'done';
ALTER TABLE workflow_run_steps ALTER COLUMN status SET DEFAULT 'running';

-- +goose Down
ALTER TABLE workflow_run_steps ALTER COLUMN status DROP DEFAULT;