# Registry API contract

Frozen. Base URL: `$REGISTRY_BASE_URL/v1`. JSON everywhere.

## Auth

- Public reads need no auth. All writes need `Authorization: Bearer <token>`.
- User tokens are minted on the dashboard. The runner uses `RUNNER_TOKEN`
  (scope `runner`) for `/jobs/next`, heartbeats, completion, and publishing.
- Private skills require a bearer token with a grant, on API and delivery alike.

## Skill tags

- Repo skills: `<owner>/<repo>` lowercased, e.g. `meta/react`.
- Local skills: `local/<name>` slugified.
- First publish reserves a tag; collisions return `409 tag-taken`.

## Jobs

- `POST /v1/jobs` → `{job_id}`. Body: `{source: {type, repo?, ref?, files?[]},
  tag?, base_version?}`. `files[]` for `upload`: `{path, sha256, content_b64}`,
  capped at 500 files / 2 MiB total.
- `GET /v1/jobs/:id` → `{job_id, status, tag?, version?, manifest?, error?}`.
- `GET /v1/jobs/next` (runner scope) → one leased job or `204`.
- `POST /v1/jobs/:id/heartbeat` (runner scope).
- `POST /v1/jobs/:id/complete` (runner scope): `{manifest, files: [...]}`.
- `POST /v1/jobs/:id/fail` (runner scope): `{error}`.
- `GET /v1/jobs?tag=&status=&cursor=` → paged list.

## Skills

- `GET /v1/skills?q=&cursor=` → paged list of public tags with latest version metadata.
- `GET /v1/skills/:tag` → metadata plus version list.
- `POST /v1/skills/:tag/reserve` → reserve a tag before first publish.

## GitHub

- `POST /v1/github/webhook` — push events only; verifies HMAC with
  `GITHUB_WEBHOOK_SECRET`; enqueues one diff job per linked skill.
- Dashboard linking uses GitHub OAuth; the registry stores installation refs,
  never user passwords.

## Delivery (served by the same Worker, CDN-cached)

- `GET /s/:tag/latest/<path>` → current version file, short cache, purged on publish.
- `GET /s/:tag/v:N/<path>` → immutable versioned file, long cache.
- `GET /s/:tag/latest/manifest.json` and `/s/:tag/v:N/manifest.json`.
- `GET /s/:tag/latest/skill.tgz` → whole-skill bundle.

## MCP (Streamable HTTP)

- `POST /mcp` (JSON-RPC): `tools/list`, `tools/call` with tools
  `list_skills`, `get_manifest`, `read_file`, `fetch_bundle_url`.
  Same visibility rules as delivery.

## Errors and paging

- Errors: `{error: {code, message}}` with matching HTTP status.
- Paged lists: `{items: [...], next_cursor: "..."|null}`.

## D1 tables (minimum)

`skills(tag, owner, visibility, repo, created_at)`,
`versions(tag, v, commit, created_at, job_id, manifest_json)`,
`jobs(id, tag, status, source_json, lease_until, created_at, updated_at)`,
`users(id, github_login, created_at)`,
`tokens(id, user_id, scope, hash, created_at)`,
`grants(tag, user_id)`.

Rate limits are set by the registry implementation and documented in its README.
