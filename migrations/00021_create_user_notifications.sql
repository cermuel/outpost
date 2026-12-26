-- +goose Up
CREATE TYPE notification_event AS ENUM ('response_submitted', 'form_limit_reached', 'workflow_run_failed');
CREATE TYPE notification_channel AS ENUM ('email', 'in_app');
CREATE TYPE notification_frequency AS ENUM ('instant', 'daily', 'off');

CREATE TABLE IF NOT EXISTS notification_preferences (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    workspace_id UUID NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
    form_id UUID REFERENCES forms (id) ON DELETE CASCADE,
    event notification_event NOT NULL,
    channel notification_channel NOT NULL,
    frequency notification_frequency NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX notification_preferences_workspace_uniq
    ON notification_preferences (user_id, workspace_id, event, channel)
    WHERE form_id IS NULL;

CREATE UNIQUE INDEX notification_preferences_form_uniq
    ON notification_preferences (user_id, workspace_id, form_id, event, channel)
    WHERE form_id IS NOT NULL;

CREATE TABLE IF NOT EXISTS notifications (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    workspace_id UUID NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
    form_id UUID REFERENCES forms (id) ON DELETE CASCADE,
    event notification_event NOT NULL,
    title TEXT NOT NULL,
    body TEXT NOT NULL DEFAULT '',
    link TEXT,
    data JSONB NOT NULL DEFAULT '{}',
    in_app BOOL NOT NULL DEFAULT true,
    digest_pending BOOL NOT NULL DEFAULT false,
    read_at TIMESTAMPTZ,
    emailed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX notifications_inbox_idx
    ON notifications (user_id, workspace_id, created_at DESC)
    WHERE in_app;

CREATE INDEX notifications_unread_idx
    ON notifications (user_id, workspace_id)
    WHERE in_app AND read_at IS NULL;

CREATE INDEX notifications_digest_idx
    ON notifications (user_id, workspace_id, created_at)
    WHERE digest_pending;

-- +goose Down
DROP TABLE IF EXISTS notifications;
DROP TABLE IF EXISTS notification_preferences;
DROP TYPE IF EXISTS notification_frequency;
DROP TYPE IF EXISTS notification_channel;
DROP TYPE IF EXISTS notification_event;