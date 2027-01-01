-- +goose Up
CREATE TABLE IF NOT EXISTS response_imports (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    form_id UUID NOT NULL REFERENCES forms (id) ON DELETE CASCADE,
    file_name TEXT NOT NULL,
    created_by UUID REFERENCES users (id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX response_imports_form_idx ON response_imports (form_id, created_at DESC);

ALTER TABLE responses
    ADD COLUMN import_id UUID REFERENCES response_imports (id) ON DELETE SET NULL,
    ADD COLUMN import_hash TEXT;

CREATE INDEX responses_import_idx ON responses (import_id) WHERE import_id IS NOT NULL;
CREATE INDEX responses_import_hash_idx ON responses (form_id, import_hash) WHERE import_hash IS NOT NULL;

-- +goose Down
DROP INDEX IF EXISTS responses_import_hash_idx;
DROP INDEX IF EXISTS responses_import_idx;
ALTER TABLE responses
    DROP COLUMN IF EXISTS import_hash,
    DROP COLUMN IF EXISTS import_id;
DROP TABLE IF EXISTS response_imports;
