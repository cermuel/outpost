-- +goose Up
CREATE TYPE form_status AS ENUM ('draft', 'published', 'closed');

CREATE TABLE IF NOT EXISTS forms (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id UUID NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
    public_id TEXT UNIQUE NOT NULL,
    title TEXT NOT NULL DEFAULT '',
    field_count INT NOT NULL DEFAULT 0,
    status form_status NOT NULL DEFAULT 'draft',
    draft JSONB NOT NULL,
    settings JSONB NOT NULL DEFAULT '{}',
    created_by UUID NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    updated_by UUID REFERENCES users (id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    published_at TIMESTAMPTZ,
    closes_at TIMESTAMPTZ,
    deleted_at TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS form_versions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    form_id UUID NOT NULL REFERENCES forms (id) ON DELETE CASCADE,
    version INT NOT NULL,
    schema JSONB NOT NULL,
    published_by UUID NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (form_id, version)
);

ALTER TABLE forms
    ADD COLUMN published_version_id UUID REFERENCES form_versions (id) ON DELETE SET NULL;

CREATE INDEX forms_workspace_list_idx ON forms (workspace_id, deleted_at, updated_at DESC);

-- +goose Down
ALTER TABLE forms DROP COLUMN IF EXISTS published_version_id;
DROP TABLE IF EXISTS form_versions;
DROP TABLE IF EXISTS forms;
DROP TYPE IF EXISTS form_status;