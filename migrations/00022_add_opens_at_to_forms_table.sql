-- +goose Up
ALTER TABLE forms ADD COLUMN opens_at TIMESTAMPTZ;

-- +goose Down
ALTER TABLE forms DROP COLUMN IF EXISTS opens_at;
