-- +goose Up
CREATE INDEX responses_form_started_idx ON responses (form_id, started_at);

-- +goose Down
DROP INDEX IF EXISTS responses_form_started_idx;
