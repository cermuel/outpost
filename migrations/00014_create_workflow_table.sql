-- +goose Up
CREATE TYPE workflow_trigger AS ENUM ('started', 'submitted');

CREATE TABLE IF NOT EXISTS workflows (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id UUID NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
    form_id UUID NOT NULL REFERENCES forms (id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    webhook_secret TEXT,
    enabled BOOL NOT NULL DEFAULT false,
    graph JSONB NOT NULL DEFAULT '{}',
    trigger workflow_trigger NOT NULL,
    created_by UUID NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    updated_by UUID REFERENCES users (id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS workflow_versions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workflow_id UUID NOT NULL REFERENCES workflows (id) ON DELETE CASCADE,
    version INT NOT NULL,
    graph JSONB NOT NULL,
    published_by UUID NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (workflow_id, version)
);

ALTER TABLE workflows
    ADD COLUMN active_version_id UUID REFERENCES workflow_versions (id) ON DELETE SET NULL;

CREATE INDEX workflows_form_idx ON workflows (form_id, deleted_at, updated_at DESC);
CREATE INDEX workflows_trigger_idx ON workflows (form_id, trigger) WHERE enabled AND deleted_at IS NULL;


-- +goose Down
ALTER TABLE IF EXISTS workflows DROP COLUMN IF EXISTS active_version_id;
DROP TABLE IF EXISTS workflow_versions;
DROP TABLE IF EXISTS workflows;
DROP TYPE IF EXISTS workflow_trigger;

