# Registry API

Base URL `$REGISTRY_BASE_URL/v1`. JSON everywhere. Delivery and MCP routes
live on the same Worker and are covered in [Skill delivery](delivery.md) and
[MCP server](mcp.md).

## Auth

- Public reads need no auth. All writes need
  `Authorization: Bearer <token>`.
- User tokens are minted on the dashboard.
- The runner uses `RUNNER_TOKEN` (scope `runner`) for `/jobs/next`,
  heartbeats, completion, and publishing.
- Private skills require a bearer token with a grant, on API and delivery
  alike.

## Jobs

Submit generation work and follow it:

- `POST /v1/jobs` → `{job_id}`. Body:
  `{source: {type, repo?, ref?, files?[]}, tag?, base_version?}`.
  `files[]` is for `upload` sources: `{path, sha256, content_b64}`, capped
  at 500 files / 2 MiB total.
- `GET /v1/jobs/:id` →
  `{job_id, status, tag?, version?, manifest?, error?}`.
- `GET /v1/jobs?tag=&status=&cursor=` → paged list.

Runner-only (`runner` scope):

- `GET /v1/jobs/next` → one leased job, or `204` when the queue is empty.
- `POST /v1/jobs/:id/heartbeat` → renew the claim lease.
- `POST /v1/jobs/:id/complete` → `{manifest, files: [...]}`.
- `POST /v1/jobs/:id/fail` → `{error}`.

Job status follows the lifecycle `queued → claimed → provisioning →
scanning → generating → publishing → done`, with `failed` reachable from any
state. See [Runner](runner.md).

## Skills

- `GET /v1/skills?q=&cursor=` → paged list of public tags with latest
  version metadata.
- `GET /v1/skills/:tag` → metadata plus version list.
- `POST /v1/skills/:tag/reserve` → reserve a tag before first publish.

Tags are `<owner>/<repo>` lowercased for repos and `local/<name>` slugified
for local skills. First publish reserves a tag; collisions return
`409 tag-taken`.

## GitHub

- `POST /v1/github/webhook` — push events only; verifies HMAC with
  `GITHUB_WEBHOOK_SECRET`; enqueues one diff job per linked skill.

Dashboard linking uses GitHub OAuth; the registry stores installation refs,
never user passwords. See [GitHub integration](github.md).

## Errors and paging

Errors are `{error: {code, message}}` with a matching HTTP status, e.g.
`409 tag-taken`. Paged lists are `{items: [...], next_cursor: "..."|null}`;
pass `next_cursor` back as `cursor` for the next page.

Rate limits are set by the registry implementation and documented in its
README (`registry/`).

## Data model

Minimum D1 tables: `skills(tag, owner, visibility, repo, created_at)`,
`versions(tag, v, commit, created_at, job_id, manifest_json)`,
`jobs(id, tag, status, source_json, lease_until, created_at, updated_at)`,
`users(id, github_login, created_at)`,
`tokens(id, user_id, scope, hash, created_at)`, `grants(tag, user_id)`.
Skill objects themselves live in R2 under `skills/<tag>/v<N>/<path>`; see
[Manifests and bundles](manifest.md).
