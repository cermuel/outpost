-- +goose Up
CREATE TYPE workspace_member_role AS ENUM ('owner', 'admin', 'editor', 'viewer');

CREATE TABLE IF NOT EXISTS workspace_members (
    user_id UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    workspace_id UUID NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
    role workspace_member_role NOT NULL DEFAULT 'editor',    
    created_at TIMESTAMPTZ DEFAULT now(),
    PRIMARY KEY (workspace_id, user_id)
);

CREATE INDEX workspace_members_user_id_idx ON workspace_members (user_id);

-- +goose Down
DROP TABLE IF EXISTS workspace_members;
DROP TYPE IF EXISTS workspace_member_role;

