# Runner

The runner turns queued jobs into published skills. It polls the registry,
provisions one boxd sandbox per job, runs the Muse Ember agent inside the
sandbox boundary, publishes the skill, and destroys the machine. It never
serves skills itself — the registry does that. Go module
`github.com/shellhaki/skillgen/runner` (frozen path); it runs anywhere with
`boxd` and a `RUNNER_TOKEN`.

## Job lifecycle

`queued → claimed → provisioning → scanning → generating → publishing → done`
with `failed` reachable from any state.

- The runner claims work via `GET /v1/jobs/next` (one leased job, or `204`
  when empty) and holds the lease with `POST /v1/jobs/:id/heartbeat`.
- An expired lease returns the job to `queued`, so a crashed runner never
  wedges the queue.
- Completion uploads `{manifest, files: [...]}`; failure uploads `{error}`.
  See [Registry API](registry-api.md).

## Job sources

- `github-public`: the runner clones the public repo at a pinned commit in
  the sandbox.
- `github-private`: same, with a short-lived installation token from the
  registry. See [GitHub integration](github.md).
- `upload`: a local directory snapshot sent with the job (`{path, sha256,
  content_b64}` per file, capped at 500 files / 2 MiB total).

Update jobs carry `base_version` plus a changed-file list; the agent reviews
only those files and the previous manifest.

## The generation agent

Inside the sandbox boundary the runner drives a tool-loop agent calling the
Meta Model API (`muse-ember-1.1`, configured via `MUSE_EMBER_BASE_URL` and
`MODEL_API_KEY`). The agent scans the source, writes the skill, and the
runner publishes the result through the completion endpoint.

## Cost guards

- Per-run token caps enforced by the runner (configurable; documented in
  `runner/`).
- Commit cache: an identical `(repo, commit)` reuses the published skill.
- Diff-only updates for pushes and local re-runs.
- Every sandbox gets a boxd delete-after timer as a safety net plus explicit
  destroy after publish.

## Operating

Dry-run is the default (`RUNNER_DRY_RUN=true`): the runner exercises the
lifecycle without provisioning sandboxes or calling the model. For a real
run it needs `RUNNER_TOKEN` (scope `runner`), `BOXD_TOKEN`, `BOXD_ORG`,
optionally `BOXD_REGION`, and `MODEL_API_KEY`. See
[Self-hosting](self-hosting.md) for the full environment.

Live boxd provisioning and live Ember generation runs have not been executed
yet; they need account credentials and spend money. Dry-run mode plus the
runner's tests and fixtures keep that step to configuration only.
