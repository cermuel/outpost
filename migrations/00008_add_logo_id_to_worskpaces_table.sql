-- +goose Up
ALTER TABLE workspaces ADD COLUMN IF NOT EXISTS logo_id TEXT;

-- +goose Down
ALTER TABLE workspaces DROP COLUMN IF EXISTS logo_id;
