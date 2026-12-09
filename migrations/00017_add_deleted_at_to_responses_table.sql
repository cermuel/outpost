-- +goose Up
ALTER TABLE responses ADD COLUMN deleted_at TIMESTAMPTZ;

CREATE INDEX responses_trash_idx ON responses (deleted_at) WHERE deleted_at IS NOT NULL;

-- +goose Down
DROP INDEX IF EXISTS responses_trash_idx;
ALTER TABLE responses DROP COLUMN IF EXISTS deleted_at;
