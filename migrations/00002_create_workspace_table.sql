-- +goose Up
CREATE TYPE workspace_plan AS ENUM ('free', 'pro', 'max', 'custom');

CREATE TABLE IF NOT EXISTS workspaces (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name TEXT NOT NULL,
    slug TEXT UNIQUE NOT NULL,
    plan workspace_plan NOT NULL DEFAULT 'free',
    created_by UUID NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    created_at TIMESTAMPTZ DEFAULT now()
);

CREATE INDEX worskspace_created_by_idx ON workspaces (created_by);

-- +goose Down
DROP TABLE IF EXISTS workspaces;
DROP TYPE IF EXISTS workspace_plan;
