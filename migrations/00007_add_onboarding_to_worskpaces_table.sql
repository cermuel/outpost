-- +goose Up
ALTER TABLE workspaces
    ADD COLUMN onboarding_completed_at TIMESTAMPTZ,
    ADD COLUMN onboarding_responses JSONB,
    ADD COLUMN logo TEXT,
    ADD COLUMN color TEXT;

-- +goose Down
ALTER TABLE workspaces
    DROP COLUMN color,
    DROP COLUMN logo,
    DROP COLUMN onboarding_responses,
    DROP COLUMN onboarding_completed_at;