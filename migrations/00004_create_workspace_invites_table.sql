-- +goose Up
CREATE TABLE IF NOT EXISTS workspace_invites (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id UUID NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
    role workspace_member_role NOT NULL DEFAULT 'editor',    
    email TEXT NOT NULL,
    accepted_at TIMESTAMPTZ,
    expires_at TIMESTAMPTZ,
    invited_by UUID NOT NULL REFERENCES users (id),
    token_hash TEXT NOT NULL,
    created_at TIMESTAMPTZ DEFAULT now()
);

CREATE UNIQUE INDEX workspace_invites_pending_idx
    ON workspace_invites (workspace_id, lower(email))
    WHERE accepted_at IS NULL;

-- +goose Down
DROP TABLE IF EXISTS workspace_invites;

