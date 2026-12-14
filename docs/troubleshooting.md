# Troubleshooting

Errors are `{error: {code, message}}` with a matching HTTP status. Fix the
code first; the message adds context.

## Common errors

- `401` — missing or invalid bearer token. Writes always need
  `Authorization: Bearer <token>`; mint a user token on the dashboard.
- `403` — valid token without a grant. Private skills need a grant on both
  the API and delivery; ask the skill owner.
- `404` — unknown tag, version, or path. Check the tag spelling
  (`<owner>/<repo>` lowercased, `local/<name>` slugified) and confirm the
  version exists in the manifest.
- `409 tag-taken` — first publish to a reserved tag. Pick another tag or
  reserve yours up front with `POST /v1/skills/:tag/reserve`.
- Cap errors — `upload` sources are capped at 500 files / 2 MiB total.
  Trim build output and dependencies, then resubmit.
- Webhook `401` — HMAC mismatch. `GITHUB_WEBHOOK_SECRET` must be identical
  in the GitHub App settings and the registry environment.
- Job stuck in `claimed` — the runner's lease expired and the job returns to
  `queued` on its own. If it never gets claimed, no runner is polling.
- Job `failed` — read `error` on `GET /v1/jobs/:id`. Fix the cause and
  resubmit; the commit cache means unchanged retries cost nothing.

## Stale reads

`/latest/...` caches for 60 seconds and purges on publish. If you just
published and still see old bytes, wait a minute or fetch the versioned URL
from the fresh manifest. Versioned `/v:N/...` URLs never change.

## FAQ

**Do I reinstall stubs to get updates?** No. Stubs never change after
install; they point at `latest`, which moves on every publish. Re-running
`hstack add` just refreshes the stub in place.

**Can a read straddle two versions?** No. Reference links are absolute
versioned URLs, so following them keeps you on one version. See
[Skill delivery](delivery.md#no-mixed-reads).

**Where do tokens live?** User tokens are minted on the dashboard and sent
as `Authorization: Bearer <token>`. The runner's `RUNNER_TOKEN` has scope
`runner`. The registry stores only token hashes.

**Why is my skill empty after linking GitHub?** Pushes enqueue diff jobs;
nothing generates until the first push lands (or you submit a job by hand).
Watch the job status move from `queued` to `done`.

**Still stuck?** Each component README documents its own logs, dry-run, and
fixture modes: `cli/`, `registry/`, `runner/`, `apps/web/`. Start dry
before spending sandbox or model budget.
