# Architecture

Frozen. Components build against this; conflicts go to the integrator, never to silent drift.

## Components

```
agents ── fetch ──▶ delivery (R2 + CDN, versioned URLs)
                       ▲ publish
                    registry API (Workers + D1) ◀── dashboard / CLI
                       ▲ claim/complete (poll)
                    runner (Go, anywhere) ── drives ──▶ boxd sandbox ── calls ──▶ Meta Model API (muse-ember-1.1)
                       ▲ enqueue
                    GitHub webhooks (push → diff job)
```

- `apps/web`: marketing site, dashboard, docs renderer. Talks to the registry API only.
- `cli`: submits jobs, polls status, installs stubs. Talks to the registry API only.
- `registry`: REST API, D1 metadata, R2 skill objects, delivery routes, GitHub
  webhooks, MCP server. Never runs generation itself.
- `runner`: polls `GET /v1/jobs/next`, provisions one boxd machine per job, runs
  the Ember tool-loop agent inside the sandbox boundary, publishes the skill,
  destroys the machine. Runs anywhere with `boxd` and a `RUNNER_TOKEN`.
- `docs`: Markdown source rendered by the web app.
- `brand`: logo kit plus `tokens.json` consumed by the web theme.

## Module paths (frozen)

- Go CLI: `github.com/shellhaki/skillgen/cli`
- Go runner: `github.com/shellhaki/skillgen/runner`
- Registry worker npm name: `@hstack/skillgen-registry`
- Web app npm name: `@hstack/skillgen-web`

Assumes the GitHub repo is `shellhaki/skillgen`. If the name changes at publish
time, the integrator renames these everywhere.

## Job lifecycle

`queued → claimed → provisioning → scanning → generating → publishing → done`
with `failed` reachable from any state. The runner holds a lease via heartbeat;
an expired lease returns the job to `queued`. Job sources:

- `github-public`: runner clones the public repo at a pinned commit in the sandbox.
- `github-private`: same, with a short-lived installation token from the registry.
- `upload`: local directory snapshot uploaded by the CLI (capped size/count, see API.md).

Update jobs carry `base_version` plus a changed-file list; the agent reviews
only those files and the previous manifest.

## Cost guards

- Per-run token caps enforced by the runner (configurable, documented in `runner/`).
- Commit cache: identical `(repo, commit)` reuses the published skill.
- Diff-only updates for pushes and local re-runs.
- Every sandbox gets a boxd delete-after timer as a safety net plus explicit destroy.

## Non-goals for this build

Live Cloudflare deploy, live boxd provisioning, and live Ember generation runs
are out of scope: they need account credentials and spend money. Every component
ships with config, dry-run or fixture modes, tests, and docs so those runs are
one credentials step away.
