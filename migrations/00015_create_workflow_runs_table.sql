-- +goose Up
CREATE TYPE workflow_run_status AS ENUM ('running', 'waiting', 'done', 'failed', 'cancelled');
CREATE TYPE workflow_run_step_status AS ENUM ('done', 'skipped', 'failed');

CREATE TABLE IF NOT EXISTS workflow_runs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workflow_id UUID NOT NULL REFERENCES workflows (id) ON DELETE CASCADE,
    response_id UUID NOT NULL REFERENCES responses (id) ON DELETE CASCADE,
    version_id UUID NOT NULL REFERENCES workflow_versions (id),
    status workflow_run_status NOT NULL DEFAULT 'running',
    node_id TEXT,
    error TEXT,
    started_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    finished_at TIMESTAMPTZ,
    resume_at TIMESTAMPTZ,
    UNIQUE (response_id, workflow_id)
);

CREATE INDEX workflow_runs_workflow_idx ON workflow_runs (workflow_id, started_at DESC);
CREATE INDEX workflow_runs_due_idx ON workflow_runs (resume_at) WHERE status = 'waiting';

CREATE TABLE IF NOT EXISTS workflow_run_steps (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workflow_run_id UUID NOT NULL REFERENCES workflow_runs (id) ON DELETE CASCADE,
    node_id TEXT NOT NULL,
    kind TEXT NOT NULL,
    status workflow_run_step_status NOT NULL,
    attempts INT NOT NULL DEFAULT 0,
    branch TEXT,
    output JSONB,
    error TEXT,
    started_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    finished_at TIMESTAMPTZ,
    UNIQUE (workflow_run_id, node_id)
);

-- +goose Down
DROP TABLE IF EXISTS workflow_run_steps;
DROP TABLE IF EXISTS workflow_runs;
DROP TYPE IF EXISTS workflow_run_step_status;
DROP TYPE IF EXISTS workflow_run_status;