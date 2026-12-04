-- +goose Up
CREATE TABLE IF NOT EXISTS responses (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    form_id UUID NOT NULL REFERENCES forms(id) ON DELETE CASCADE,
    version_id UUID NOT NULL REFERENCES form_versions(id),
    answers JSONB NOT NULL, 
    meta JSONB NOT NULL DEFAULT '{}',
    started_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    submitted_at TIMESTAMPTZ
);

CREATE INDEX responses_form_idx ON responses (form_id, submitted_at DESC);

-- +goose Down
DROP TABLE IF EXISTS responses;
