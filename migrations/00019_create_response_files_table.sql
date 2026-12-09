-- +goose Up
CREATE TABLE IF NOT EXISTS response_files (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    response_id UUID NOT NULL REFERENCES responses (id) ON DELETE CASCADE,
    field_id TEXT NOT NULL,
    public_id TEXT NOT NULL,
    resource_type TEXT NOT NULL,
    url TEXT NOT NULL,
    name TEXT NOT NULL,
    mime TEXT NOT NULL,
    size BIGINT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX response_files_response_idx ON response_files (response_id, field_id);

-- +goose Down
DROP TABLE IF EXISTS response_files;
