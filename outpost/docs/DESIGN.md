# Outpost: system design

Form builder and manager. Go API + Vue frontends + PostgreSQL.
Schema: [`api/migrations/00001_init.sql`](../api/migrations/00001_init.sql).

---

## 1. Components

| Component | Tech | Job |
|---|---|---|
| Builder app | Vue 3 SPA (`web/src/builder`) | Creators: forms, logic, responses, automations |
| Form renderer | Vue 3, small bundle (`web/src/renderer`) | Respondents: open link, fill, submit |
| API | Go, `chi`, JWT (`golang-jwt/jwt/v5`), `pgx` + `sqlc` | All reads/writes, validation, auth |
| Workers | Go, River (same binary, separate goroutines or `--worker` flag) | Automations, emails, webhooks, cleanup |
| Database | PostgreSQL 16+ | Everything, including the job queue |
| File storage | S3 / Cloudflare R2 (MinIO locally) | Uploaded files, via presigned URLs |
| Email | Resend / Postmark / SES | Codes, confirmations, notifications |

One Go binary runs both the API and the workers, and serves the built Vue files. Split them later only if needed.

---

## 2. Data model in one page

```
users ──< workspace_members >── workspaces ──< forms ──< form_versions
                                     │           │            │
                                     │           ├──< responses >┘ (each response points to the version it answered)
                                     │           │       ├──< uploads
                                     │           │       ├──< response_notes
                                     │           │       └──< automation_runs
                                     │           ├──< automations ──< automation_runs
                                     │           ├──< respondent_verifications
                                     │           └──< form_events
                                     ├──< integrations, templates, folders, api_keys, audit_logs
```

### Key decisions

1. **Draft vs published are separate.** `forms.draft_definition` is the working copy the builder autosaves.
   Publishing copies it into a new immutable `form_versions` row and points `forms.published_version_id` at it.
   Creators can keep editing a live form without respondents seeing half-finished changes.
2. **Responses point to a version.** Old answers always match the questions people saw.
3. **The form definition is JSONB, not tables of fields.** Fields, pages and logic are read and written as one document,
   so templates, duplication, versioning and AI generation become "copy a JSON blob".
4. **Field `key`s never change once published.** Labels can change; keys can't. Answers are stored by key, so CSV
   columns and analytics stay stable across versions.
5. **Lifecycle status is the creator's choice; time and cap rules are derived.** `status` ∈ draft, published, paused,
   closed, archived. The *effective* state is computed on every read:

   ```go
   func EffectiveState(f Form, now time.Time) State {
       switch f.Status {
       case "draft", "paused", "closed", "archived":
           return State(f.Status)
       }
       // status == "published"
       if f.OpensAt != nil && now.Before(*f.OpensAt) { return "scheduled" }
       if f.ClosesAt != nil && !now.Before(*f.ClosesAt) { return "closed" }
       if f.MaxResponses != nil && f.ResponseCount >= *f.MaxResponses { return "closed" }
       return "open"
   }
   ```
   A River periodic job still fires the `form_closed` automation trigger when a deadline passes, but correctness never depends on it.
6. **One response per person needs a trusted identity.** A DB check only allows it with `verified_email` or `account`.
   `responses.identity_key` is set only on such forms, and a partial unique index enforces it. In-progress and
   completed responses share the same row, so resuming isn't a second response.
7. **Response caps are atomic.** On submit:
   ```sql
   UPDATE forms SET response_count = response_count + 1
   WHERE id = $1 AND (max_responses IS NULL OR response_count < max_responses)
   RETURNING response_count;
   ```
   No row returned means the form is full. Two people can't both take the last slot.

---

## 3. Form definition format

Stored in `forms.draft_definition` and `form_versions.definition`. Same shape for templates.

```json
{
  "schemaVersion": 1,
  "pages": [
    {
      "id": "pg_about",
      "title": "About you",
      "fields": [
        { "key": "full_name", "type": "short_text", "label": "Full name", "required": true,
          "validation": { "maxLength": 120 } },
        { "key": "source", "type": "single_choice", "label": "How did you hear about us?",
          "options": [
            { "value": "twitter", "label": "Twitter / X" },
            { "value": "friend",  "label": "A friend" },
            { "value": "other",   "label": "Other" }
          ] },
        { "key": "source_other", "type": "short_text", "label": "Please specify", "required": true,
          "visibleWhen": { "field": "source", "op": "eq", "value": "other" } }
      ]
    },
    {
      "id": "pg_docs",
      "title": "Documents",
      "visibleWhen": { "field": "source", "op": "neq", "value": "twitter" },
      "fields": [
        { "key": "cv", "type": "file", "label": "Upload your CV", "required": true,
          "validation": { "maxSizeMB": 10, "accept": ["application/pdf"] } }
      ]
    }
  ],
  "endings": [
    { "id": "end_default", "title": "Thanks {{full_name}}!", "body": "We'll be in touch." }
  ]
}
```

**Field types (v1):** `short_text`, `long_text`, `email`, `number`, `phone`, `url`, `date`, `single_choice`,
`multi_choice`, `dropdown`, `checkbox`, `rating`, `scale`, `file`, `hidden`, `statement` (display only).

**Condition format** (used by `visibleWhen` on fields/pages and by `automations.conditions`):

```json
{ "all": [
    { "field": "source", "op": "eq", "value": "other" },
    { "any": [ { "field": "age", "op": "gte", "value": 18 },
               { "field": "guardian_ok", "op": "eq", "value": true } ] }
] }
```
Operators: `eq`, `neq`, `in`, `not_in`, `contains`, `gt`, `gte`, `lt`, `lte`, `empty`, `not_empty`.
Groups: `all`, `any`, `not`.

**Rules both evaluators follow:**
- A field is visible only if its page is visible and its own `visibleWhen` passes (or it has none).
- Hidden fields are never required, and their answers are dropped on submit.
- A condition that references a hidden field treats it as empty.
- Conditions may only reference fields on the same or earlier pages (the builder enforces this, so there are no cycles).

**Two evaluators, one test suite.** `web/src/shared/logic` (TypeScript) and `api/internal/logic` (Go) both run
every case in `spec/logic-cases/*.json`:

```json
{ "name": "other shows specify field",
  "definition": { "...": "..." },
  "answers": { "source": "other" },
  "expectVisible": ["full_name", "source", "source_other", "cv"] }
```

**Answers format** (`responses.answers`):
```json
{ "full_name": "Ada", "source": "other", "source_other": "Newsletter",
  "cv": [{ "uploadId": "0193…", "name": "cv.pdf", "size": 182044 }] }
```

---

## 4. Key flows

### 4.1 Publish
1. Validate `draft_definition` (unique keys, valid options, conditions only reference earlier fields, published keys not removed or renamed by accident).
2. In one transaction: insert `form_versions (version = max+1)`, set `forms.published_version_id`, set `status = 'published'` if it was draft, write `audit_logs`.
3. Cache the version JSON by `version_id`. It's immutable, so it can be cached forever.

### 4.2 Respondent opens `/f/{public_id}`
1. `GET /public/forms/{public_id}` → effective state. If not `open`, return the "closed" or "opens soon" page data.
2. Return the published definition, minus anything private (automation config, internal notes).
3. Record a `view` event (batched).

### 4.3 Identity
| Mode | What happens |
|---|---|
| `anonymous` | Nothing. A `resume_token` cookie enables save and resume. |
| `email` | Email is just a required field. No uniqueness. |
| `verified_email` | `POST …/verify/start` emails a 6-digit code (stored hashed, 10 min expiry, 5 attempts, rate limited per email and IP). `POST …/verify/confirm` returns a respondent JWT (`aud=respondent`, `form_id` + `email` claims, 2h expiry), separate from creator tokens. |
| `account` | The respondent signs in to Outpost (or later, SSO). |

If the form enforces one response per identity, look up `(form_id, identity_key)`:
- **in_progress** → resume it
- **completed** → show "already responded", or open it for editing if `allow_edit_after_submit`

### 4.4 Save and resume
`PATCH /public/responses/{id}` with partial `answers` and `current_page`, debounced from the renderer.
Light validation only (types, sizes). Full validation happens on submit.

### 4.5 File upload
1. `POST /public/forms/{id}/uploads` `{field_key, filename, content_type, size}` → server checks the field's
   rules, inserts `uploads(status=pending)`, and returns a presigned PUT URL (5 min expiry, content type and length enforced).
2. The browser uploads directly to S3/R2.
3. `POST /public/uploads/{id}/complete` → server `HEAD`s the object to confirm size and type → `status = uploaded`.
4. On submit, referenced uploads become `attached`. A nightly job deletes unattached uploads older than 24h, from both storage and the DB.
5. Downloads in the builder use short-lived presigned GET URLs. Buckets are never public.

### 4.6 Submit (the important one)
All in **one database transaction**:
1. Load the response, its `form_version`, and the form `FOR UPDATE`. Check the effective state is `open` and identity rules pass.
2. Run the **Go logic engine** on the answers: compute visible fields, drop hidden answers, check required fields, types, validation rules, and that uploads belong to this response.
3. Atomic cap increment (section 2, decision 7). If the form is full → roll back, return `409 form_full`.
4. Set `status = completed`, `submitted_at = now()`, attach uploads.
5. For each enabled automation with `trigger = response_submitted`, **insert River jobs in the same transaction** (`riverClient.InsertTx`).
   If the transaction rolls back, no jobs exist. If it commits, they're guaranteed to run. Transactional outbox, built in.
6. Commit → return the ending page (with `{{field}}` values filled in).

### 4.7 Automations
- **Worker job:** load automation + response → evaluate `conditions` with the same logic engine → run actions in order → write an `automation_runs` row per action.
- **Actions (v1):** `send_email` (to owner, respondent, or a fixed address; template with `{{field}}` variables), `webhook`, `slack`, `set_review_status`, `add_tag`.
- **Webhooks:** JSON POST with headers `Outpost-Signature: t=<ts>,v1=<HMAC-SHA256(secret, ts.body)>` and `Outpost-Event-Id`.
  10s timeout. River retries with exponential backoff, about 8 attempts over about a day. Block private IP ranges (SSRF protection).
- **Failure visibility:** the builder shows the run history from `automation_runs`, with a "retry" button that re-enqueues.

### 4.8 Analytics
- The renderer sends `view`, `start` (first answer), `page_view`, and `submit` events in batches to `POST /public/events`.
- Funnel = count of distinct `visitor_id` per event type and page. Drop-off per page comes straight from this.
- When `form_events` grows: partition by month, and roll up nightly into a `form_stats_daily` table.

---

## 5. API surface (v1)

**Auth:** `POST /auth/signup`, `/auth/login`, `/auth/refresh`, `/auth/logout`, `GET /auth/sessions` (active logins), `DELETE /auth/sessions/{family_id}`, `/auth/magic-link`, `/auth/verify-email`, `/auth/reset-password`, `GET /auth/oauth/{provider}`, `GET /me`

**Workspaces:** `GET/POST /workspaces`, `GET/PATCH /workspaces/{ws}`, `GET/POST /workspaces/{ws}/members`, `PATCH/DELETE /workspaces/{ws}/members/{user}`, `POST /workspaces/{ws}/invites`, `POST /invites/{token}/accept`

**Forms:** `GET/POST /workspaces/{ws}/forms` (POST takes optional `template_id`), `GET/PATCH/DELETE /forms/{id}`, `PUT /forms/{id}/draft`, `POST /forms/{id}/publish`, `POST /forms/{id}/pause|resume|close|archive`, `POST /forms/{id}/duplicate`, `GET /forms/{id}/versions`

**Templates:** `GET /templates?category=`, `POST /workspaces/{ws}/templates` (save form as template)

**Responses:** `GET /forms/{id}/responses?status=&review=&tag=&q=&cursor=`, `GET/PATCH/DELETE /responses/{id}`, `POST /responses/{id}/notes`, `GET /forms/{id}/responses/export?format=csv`, `GET /forms/{id}/analytics`

**Automations:** `GET/POST /forms/{id}/automations`, `PATCH/DELETE /automations/{id}`, `GET /automations/{id}/runs`, `POST /automation-runs/{id}/retry`, `POST /automations/{id}/test`

**Integrations:** `GET/POST /workspaces/{ws}/integrations`, `PATCH/DELETE /integrations/{id}`

**Public (respondent, no login, rate limited):**
`GET /public/forms/{public_id}`, `POST /public/forms/{public_id}/verify/start|confirm`, `POST /public/forms/{public_id}/responses` (start),
`PATCH /public/responses/{id}`, `POST /public/responses/{id}/submit`, `POST /public/forms/{public_id}/uploads`, `POST /public/uploads/{id}/complete`, `POST /public/events`

Pagination uses cursors (`submitted_at,id`), not offsets, so large response tables stay fast.

---

## 6. Security checklist

- **Tenancy:** every builder query is scoped by `workspace_id`, checked against `workspace_members` in middleware. Roles: owner > admin > editor > viewer.
- **Auth (JWT):**
  - **Access token:** JWT, 15 min expiry, signed with EdDSA (Ed25519) so the key can be rotated (`kid` header). Claims: `sub` (user id), `aud=builder`, `exp`, `iat`, `jti`.
    The Vue app keeps it **in memory only** (Pinia), never in `localStorage`, so an XSS bug can't read a long-lived token.
    Sent as `Authorization: Bearer …`. Workspace role is checked per request from `workspace_members`, not baked into the token, so role changes apply immediately.
  - **Refresh token:** random 32 bytes, stored hashed in `refresh_tokens`, 30-day expiry, sent as an `HttpOnly; Secure; SameSite=Strict` cookie limited to `Path=/auth/refresh`.
    On page load and when the access token expires, the app calls `POST /auth/refresh` to get a new access token plus a **rotated** refresh token.
  - **Reuse detection:** if a refresh token that was already rotated is presented again, revoke its whole `family_id` and force a new login.
  - **Logout:** revoke the family. **Password change:** revoke all of the user's refresh tokens.
  - Because only the refresh endpoint reads a cookie (and it's `SameSite=Strict`), no CSRF tokens are needed elsewhere.
  - Respondent tokens (verified email) are separate JWTs with `aud=respondent`, scoped to one form. The public API rejects builder tokens and vice versa.
- **Passwords:** argon2id. Tokens and codes are stored only as hashes.
- **Abuse:** per-IP and per-form rate limits on public routes, a honeypot field, optional Turnstile CAPTCHA per form, and a response-size limit.
- **Secrets:** integration secrets encrypted with AES-GCM, with the key from an env var.
- **Webhooks:** HMAC signatures, SSRF blocklist, and no redirects to private IPs.
- **Privacy:** store an IP hash, not the raw IP. Export and delete for a respondent's data. Log deletions to `audit_logs`.

---

## 7. Scaling path (only when needed)

1. **Day one:** one Go binary + one Postgres + R2. Handles far more than you'll get early on.
2. Put a CDN in front of the renderer assets and `GET /public/forms/*` (cache keyed by version).
3. Run workers as a separate process (`outpost worker`) so automation spikes don't slow the API.
4. Add a Postgres read replica for exports and analytics. Partition `form_events` and, much later, `responses` by `form_id` hash.

---

## 8. MVP cut

**v1:** auth (email+password, Google), workspaces + roles, builder (core field types, pages, conditional logic), templates (built-in + save your own), publish/versioning, lifecycle + schedule + cap, all 4 identity modes, save and resume, file upload, responses table + review status + tags + notes, CSV export, automations (email + webhook + Slack), basic funnel analytics.

**Later:** payments, quizzes and scoring, multiple languages, custom domains, Google Sheets sync, AI form generation, approval workflows, public API keys, SSO.
