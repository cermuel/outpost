-- Outpost: initial schema (goose migration)
-- IDs are UUIDv7, generated in Go (github.com/google/uuid NewV7) so they sort by time.
-- gen_random_uuid() is only a fallback default.

-- +goose Up
CREATE EXTENSION IF NOT EXISTS citext;

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION set_updated_at() RETURNS trigger AS $$
BEGIN
  NEW.updated_at = now();
  RETURN NEW;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

-- =====================================================================
-- Accounts
-- =====================================================================

CREATE TABLE users (
  id                uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  email             citext NOT NULL UNIQUE,
  name              text NOT NULL DEFAULT '',
  password_hash     text,                      -- NULL when the user only signs in with OAuth / magic link
  avatar_url        text,
  email_verified_at timestamptz,
  created_at        timestamptz NOT NULL DEFAULT now(),
  updated_at        timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE oauth_accounts (
  provider         text NOT NULL,              -- 'google', 'github'
  provider_user_id text NOT NULL,
  user_id          uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  created_at       timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (provider, provider_user_id)
);
CREATE INDEX oauth_accounts_user_idx ON oauth_accounts (user_id);

-- Auth is JWT: short-lived access tokens (not stored) + long-lived refresh
-- tokens (stored hashed here). Every refresh rotates the token. If a token
-- that was already rotated is used again, it was stolen: revoke its family.
CREATE TABLE refresh_tokens (
  id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id     uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  family_id   uuid NOT NULL,              -- one per login; shared by every rotation of it
  token_hash  bytea NOT NULL UNIQUE,
  user_agent  text,                       -- shown in "active sessions" UI
  expires_at  timestamptz NOT NULL,
  rotated_at  timestamptz,                -- set when exchanged for a new token
  revoked_at  timestamptz,                -- logout, password change, or reuse detected
  created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX refresh_tokens_user_idx ON refresh_tokens (user_id);
CREATE INDEX refresh_tokens_family_idx ON refresh_tokens (family_id);
CREATE INDEX refresh_tokens_expiry_idx ON refresh_tokens (expires_at);

-- One-time tokens for account flows. Only the SHA-256 hash is stored.
CREATE TABLE auth_tokens (
  token_hash bytea PRIMARY KEY,
  user_id    uuid REFERENCES users(id) ON DELETE CASCADE,
  email      citext NOT NULL,
  purpose    text NOT NULL CHECK (purpose IN ('verify_email', 'reset_password', 'magic_link')),
  expires_at timestamptz NOT NULL,
  used_at    timestamptz,
  created_at timestamptz NOT NULL DEFAULT now()
);

-- =====================================================================
-- Workspaces (tenancy)
-- =====================================================================

CREATE TABLE workspaces (
  id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  name       text NOT NULL,
  slug       text NOT NULL UNIQUE,
  plan       text NOT NULL DEFAULT 'free',      -- room for billing later
  created_by uuid REFERENCES users(id) ON DELETE SET NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE workspace_members (
  workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
  user_id      uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  role         text NOT NULL CHECK (role IN ('owner', 'admin', 'editor', 'viewer')),
  created_at   timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (workspace_id, user_id)
);
CREATE INDEX workspace_members_user_idx ON workspace_members (user_id);

CREATE TABLE workspace_invites (
  id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
  email        citext NOT NULL,
  role         text NOT NULL CHECK (role IN ('admin', 'editor', 'viewer')),
  token_hash   bytea NOT NULL UNIQUE,
  invited_by   uuid REFERENCES users(id) ON DELETE SET NULL,
  expires_at   timestamptz NOT NULL,
  accepted_at  timestamptz,
  created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX workspace_invites_workspace_idx ON workspace_invites (workspace_id);

CREATE TABLE folders (
  id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
  name         text NOT NULL,
  created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX folders_workspace_idx ON folders (workspace_id);

CREATE TABLE api_keys (
  id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
  name         text NOT NULL,
  prefix       text NOT NULL,                   -- first chars, shown in UI ("op_live_ab12…")
  key_hash     bytea NOT NULL UNIQUE,
  created_by   uuid REFERENCES users(id) ON DELETE SET NULL,
  last_used_at timestamptz,
  revoked_at   timestamptz,
  created_at   timestamptz NOT NULL DEFAULT now()
);

-- =====================================================================
-- Forms, versions, templates
-- =====================================================================

-- Lifecycle: status holds what the creator chose. "Scheduled" and
-- "auto-closed" are derived at read time from opens_at / closes_at /
-- max_responses, so a missed background job can never leave a form open.
CREATE TABLE forms (
  id                        uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  workspace_id              uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
  folder_id                 uuid REFERENCES folders(id) ON DELETE SET NULL,
  public_id                 text NOT NULL UNIQUE,  -- short random id used in the share link: /f/{public_id}
  title                     text NOT NULL,
  description               text,
  status                    text NOT NULL DEFAULT 'draft'
                              CHECK (status IN ('draft', 'published', 'paused', 'closed', 'archived')),
  draft_definition          jsonb NOT NULL,        -- the editable working copy (see docs/DESIGN.md)
  published_version_id      uuid,                  -- FK added after form_versions exists
  settings                  jsonb NOT NULL DEFAULT '{}'::jsonb, -- theme, thank-you message, redirect URL, language
  identity_mode             text NOT NULL DEFAULT 'anonymous'
                              CHECK (identity_mode IN ('anonymous', 'email', 'verified_email', 'account')),
  one_response_per_identity boolean NOT NULL DEFAULT false,
  allow_edit_after_submit   boolean NOT NULL DEFAULT false,
  opens_at                  timestamptz,
  closes_at                 timestamptz,
  max_responses             integer CHECK (max_responses > 0),
  response_count            integer NOT NULL DEFAULT 0, -- completed responses; incremented atomically on submit
  created_by                uuid REFERENCES users(id) ON DELETE SET NULL,
  created_at                timestamptz NOT NULL DEFAULT now(),
  updated_at                timestamptz NOT NULL DEFAULT now(),
  -- A typed email is not proof of identity, so uniqueness needs a trusted identity.
  CONSTRAINT forms_unique_needs_trusted_identity
    CHECK (NOT one_response_per_identity OR identity_mode IN ('verified_email', 'account')),
  CONSTRAINT forms_window_valid
    CHECK (opens_at IS NULL OR closes_at IS NULL OR closes_at > opens_at)
);
CREATE INDEX forms_workspace_idx ON forms (workspace_id, updated_at DESC);
CREATE INDEX forms_closes_at_idx ON forms (closes_at) WHERE status = 'published' AND closes_at IS NOT NULL;

-- Immutable snapshot made on every publish. Responses point here, so old
-- answers always line up with the exact questions people saw.
CREATE TABLE form_versions (
  id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  form_id      uuid NOT NULL REFERENCES forms(id) ON DELETE CASCADE,
  version      integer NOT NULL,
  definition   jsonb NOT NULL,
  published_by uuid REFERENCES users(id) ON DELETE SET NULL,
  published_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (form_id, version)
);

ALTER TABLE forms
  ADD CONSTRAINT forms_published_version_fk
  FOREIGN KEY (published_version_id) REFERENCES form_versions(id) ON DELETE SET NULL;

-- workspace_id NULL = built-in template shipped with Outpost.
CREATE TABLE templates (
  id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  workspace_id  uuid REFERENCES workspaces(id) ON DELETE CASCADE,
  name          text NOT NULL,
  description   text,
  category      text,                            -- 'hr', 'events', 'feedback', ...
  definition    jsonb NOT NULL,
  settings      jsonb NOT NULL DEFAULT '{}'::jsonb,
  thumbnail_url text,
  created_by    uuid REFERENCES users(id) ON DELETE SET NULL,
  created_at    timestamptz NOT NULL DEFAULT now(),
  updated_at    timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX templates_workspace_idx ON templates (workspace_id);
CREATE INDEX templates_builtin_idx ON templates (category) WHERE workspace_id IS NULL;

-- =====================================================================
-- Respondents and responses
-- =====================================================================

-- One-time codes for identity_mode = 'verified_email'.
CREATE TABLE respondent_verifications (
  id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  form_id     uuid NOT NULL REFERENCES forms(id) ON DELETE CASCADE,
  email       citext NOT NULL,
  code_hash   bytea NOT NULL,
  attempts    integer NOT NULL DEFAULT 0,       -- lock after ~5 wrong tries
  expires_at  timestamptz NOT NULL,
  verified_at timestamptz,
  created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX respondent_verifications_lookup_idx ON respondent_verifications (form_id, email, created_at DESC);

CREATE TABLE responses (
  id                        uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  form_id                   uuid NOT NULL REFERENCES forms(id) ON DELETE CASCADE,
  form_version_id           uuid NOT NULL REFERENCES form_versions(id),
  status                    text NOT NULL DEFAULT 'in_progress'
                              CHECK (status IN ('in_progress', 'completed')),
  -- Set ONLY when the form enforces one response per identity:
  -- 'email:<lowercased email>' or 'user:<uuid>'. NULL otherwise.
  identity_key              text,
  respondent_email          citext,
  respondent_email_verified boolean NOT NULL DEFAULT false,
  respondent_user_id        uuid REFERENCES users(id) ON DELETE SET NULL,
  answers                   jsonb NOT NULL DEFAULT '{}'::jsonb, -- { "<field key>": value }
  hidden_fields             jsonb NOT NULL DEFAULT '{}'::jsonb, -- values from URL params (?ref=twitter)
  current_page              integer NOT NULL DEFAULT 0,          -- for save and resume
  resume_token_hash         bytea UNIQUE,                         -- lets anonymous respondents resume
  review_status             text NOT NULL DEFAULT 'new'
                              CHECK (review_status IN ('new', 'reviewed', 'approved', 'rejected', 'spam')),
  tags                      text[] NOT NULL DEFAULT '{}',
  metadata                  jsonb NOT NULL DEFAULT '{}'::jsonb, -- user agent, ip hash, referrer, time taken
  started_at                timestamptz NOT NULL DEFAULT now(),
  submitted_at              timestamptz,
  updated_at                timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT responses_submitted_matches_status
    CHECK ((status = 'completed') = (submitted_at IS NOT NULL))
);
-- Enforces one response per person. In-progress and completed share the same
-- row, so resuming a partial response does not count as a second response.
CREATE UNIQUE INDEX responses_one_per_identity_idx ON responses (form_id, identity_key) WHERE identity_key IS NOT NULL;
CREATE INDEX responses_form_submitted_idx ON responses (form_id, submitted_at DESC) WHERE status = 'completed';
CREATE INDEX responses_form_review_idx ON responses (form_id, review_status);
CREATE INDEX responses_answers_gin_idx ON responses USING gin (answers jsonb_path_ops);
CREATE INDEX responses_tags_gin_idx ON responses USING gin (tags);
CREATE INDEX responses_stale_partials_idx ON responses (updated_at) WHERE status = 'in_progress';

CREATE TABLE response_notes (
  id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  response_id uuid NOT NULL REFERENCES responses(id) ON DELETE CASCADE,
  author_id   uuid REFERENCES users(id) ON DELETE SET NULL,
  body        text NOT NULL,
  created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX response_notes_response_idx ON response_notes (response_id, created_at);

-- File uploads go straight to S3/R2 with a presigned URL.
-- pending -> uploaded (client confirmed) -> attached (response submitted).
-- A cleanup job deletes old pending/uploaded rows AND their storage objects.
CREATE TABLE uploads (
  id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  form_id      uuid NOT NULL REFERENCES forms(id) ON DELETE CASCADE,
  response_id  uuid REFERENCES responses(id) ON DELETE CASCADE,
  field_key    text NOT NULL,
  storage_key  text NOT NULL UNIQUE,
  filename     text NOT NULL,
  content_type text NOT NULL,
  size_bytes   bigint NOT NULL CHECK (size_bytes >= 0),
  status       text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'uploaded', 'attached')),
  created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX uploads_response_idx ON uploads (response_id);
CREATE INDEX uploads_unattached_idx ON uploads (created_at) WHERE status <> 'attached';

-- =====================================================================
-- Integrations and automations
-- =====================================================================

CREATE TABLE integrations (
  id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  workspace_id     uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
  type             text NOT NULL CHECK (type IN ('webhook', 'slack', 'discord', 'google_sheets')),
  name             text NOT NULL,
  config           jsonb NOT NULL DEFAULT '{}'::jsonb, -- non-secret settings (URL, channel, sheet id)
  secret_encrypted bytea,                               -- tokens / signing secret, AES-GCM encrypted in Go
  created_by       uuid REFERENCES users(id) ON DELETE SET NULL,
  created_at       timestamptz NOT NULL DEFAULT now(),
  updated_at       timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX integrations_workspace_idx ON integrations (workspace_id);

-- trigger -> conditions (same rule format as form logic) -> ordered actions.
CREATE TABLE automations (
  id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  form_id    uuid NOT NULL REFERENCES forms(id) ON DELETE CASCADE,
  name       text NOT NULL,
  enabled    boolean NOT NULL DEFAULT true,
  trigger    text NOT NULL CHECK (trigger IN (
               'response_submitted', 'response_updated', 'review_status_changed', 'form_closed')),
  conditions jsonb,                      -- NULL = always run
  actions    jsonb NOT NULL,             -- [{ "type": "send_email", ... }, { "type": "webhook", "integration_id": ... }]
  created_by uuid REFERENCES users(id) ON DELETE SET NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX automations_form_enabled_idx ON automations (form_id, trigger) WHERE enabled;

-- One row per action execution, shown in the UI as the automation's history.
-- The actual queueing/retries are handled by River (its tables come from `river migrate-up`).
CREATE TABLE automation_runs (
  id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  automation_id uuid NOT NULL REFERENCES automations(id) ON DELETE CASCADE,
  response_id   uuid REFERENCES responses(id) ON DELETE CASCADE,
  action_index  integer NOT NULL,
  status        text NOT NULL DEFAULT 'queued'
                  CHECK (status IN ('queued', 'running', 'succeeded', 'failed', 'skipped')),
  attempt       integer NOT NULL DEFAULT 0,
  error         text,
  request       jsonb,                   -- what was sent (secrets stripped)
  response      jsonb,                   -- status code / body excerpt from the target
  started_at    timestamptz,
  finished_at   timestamptz,
  created_at    timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX automation_runs_automation_idx ON automation_runs (automation_id, created_at DESC);
CREATE INDEX automation_runs_response_idx ON automation_runs (response_id);

-- =====================================================================
-- Analytics and audit
-- =====================================================================

-- Funnel events: view -> start -> page_view -> submit. High volume, so a
-- bigint id; partition by month once it grows.
CREATE TABLE form_events (
  id              bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  form_id         uuid NOT NULL REFERENCES forms(id) ON DELETE CASCADE,
  form_version_id uuid,
  visitor_id      text NOT NULL,         -- random id kept in the browser, not personal data
  type            text NOT NULL CHECK (type IN ('view', 'start', 'page_view', 'submit')),
  page_index      integer,
  created_at      timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX form_events_form_time_idx ON form_events (form_id, created_at);

CREATE TABLE audit_logs (
  id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  workspace_id  uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
  actor_user_id uuid REFERENCES users(id) ON DELETE SET NULL,
  action        text NOT NULL,           -- 'form.published', 'response.deleted', 'member.role_changed'
  entity_type   text NOT NULL,
  entity_id     uuid,
  metadata      jsonb NOT NULL DEFAULT '{}'::jsonb,
  created_at    timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX audit_logs_workspace_time_idx ON audit_logs (workspace_id, created_at DESC);

-- =====================================================================
-- updated_at triggers
-- =====================================================================

CREATE TRIGGER users_updated_at        BEFORE UPDATE ON users        FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER workspaces_updated_at   BEFORE UPDATE ON workspaces   FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER forms_updated_at        BEFORE UPDATE ON forms        FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER templates_updated_at    BEFORE UPDATE ON templates    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER responses_updated_at    BEFORE UPDATE ON responses    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER integrations_updated_at BEFORE UPDATE ON integrations FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER automations_updated_at  BEFORE UPDATE ON automations  FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- +goose Down
DROP TABLE IF EXISTS audit_logs;
DROP TABLE IF EXISTS form_events;
DROP TABLE IF EXISTS automation_runs;
DROP TABLE IF EXISTS automations;
DROP TABLE IF EXISTS integrations;
DROP TABLE IF EXISTS uploads;
DROP TABLE IF EXISTS response_notes;
DROP TABLE IF EXISTS responses;
DROP TABLE IF EXISTS respondent_verifications;
DROP TABLE IF EXISTS templates;
ALTER TABLE IF EXISTS forms DROP CONSTRAINT IF EXISTS forms_published_version_fk;
DROP TABLE IF EXISTS form_versions;
DROP TABLE IF EXISTS forms;
DROP TABLE IF EXISTS api_keys;
DROP TABLE IF EXISTS folders;
DROP TABLE IF EXISTS workspace_invites;
DROP TABLE IF EXISTS workspace_members;
DROP TABLE IF EXISTS workspaces;
DROP TABLE IF EXISTS auth_tokens;
DROP TABLE IF EXISTS refresh_tokens;
DROP TABLE IF EXISTS oauth_accounts;
DROP TABLE IF EXISTS users;
DROP FUNCTION IF EXISTS set_updated_at();
