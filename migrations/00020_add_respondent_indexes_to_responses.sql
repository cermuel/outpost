-- +goose Up
CREATE INDEX responses_form_respondent_idx ON responses (form_id, (meta->>'respondent')) WHERE submitted_at IS NOT NULL;
CREATE INDEX responses_form_client_idx ON responses (form_id, (meta->>'client_id')) WHERE submitted_at IS NOT NULL;

-- +goose Down
DROP INDEX IF EXISTS responses_form_client_idx;
DROP INDEX IF EXISTS responses_form_respondent_idx;
