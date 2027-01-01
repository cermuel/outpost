-- +goose Up
ALTER TABLE responses
    ADD COLUMN score DOUBLE PRECISION,
    ADD COLUMN max_score DOUBLE PRECISION;

-- +goose Down
ALTER TABLE responses
    DROP COLUMN IF EXISTS max_score,
    DROP COLUMN IF EXISTS score;
