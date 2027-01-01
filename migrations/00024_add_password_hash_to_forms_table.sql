-- +goose Up
ALTER TABLE forms ADD COLUMN password_hash TEXT;

-- +goose Down
ALTER TABLE forms DROP COLUMN IF EXISTS password_hash;
