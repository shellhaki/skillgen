# Runner

Generation job runner: polls the registry, provisions one boxd sandbox per
job, runs the Muse Ember agent inside the sandbox boundary, publishes the
skill, destroys the sandbox. Owned by workstream `w/runner`; no other
workstream writes here.

Go module `github.com/shellhaki/skillgen/runner` (stdlib only). Dry-run by
default: the full pipeline runs locally with no credentials.

Lifecycle per job (`contracts/ARCHITECTURE.md`): `provisioning → scanning →
generating → publishing → done`, `failed` from anywhere. Heartbeats hold the
60 s registry lease for the whole run; an expired lease returns the job to
`queued`.

## Quickstart

```bash
go test ./...                                    # unit tests, no network
RUNNER_DRY_RUN=true go run ./cmd/runner --once --fixture ./fixtures/sample-job.json
RUNNER_DRY_RUN=true go run ./cmd/runner --once  # dry-run against a dev registry
```

The fixture path replays a canned job with no registry at all. Without
`--fixture`, dry-run polls `RUNNER_POLL_URL` (default the registry dev
server) and dry-completes: it logs the manifest it would publish instead of
calling `complete`/`fail`.

Live mode needs a registry, a model key, and `boxd` on PATH (auth via
`BOXD_TOKEN`, as the boxd CLI documents):

```bash
RUNNER_DRY_RUN=false RUNNER_TOKEN=... MODEL_API_KEY=... BOXD_TOKEN=... \
  go run ./cmd/runner
```

## Layout

- `cmd/runner/` — poll loop, `--once`/`--fixture` flags, commit-cache check.
- `internal/config/` — env config (`RUNNER_*`, `MUSE_EMBER_*`, `BOXD_*`,
  `SANDBOX_*`; see below).
- `internal/registry/` — registry API client: claim, heartbeat, complete,
  fail, latest-version/commit reads.
- `internal/boxd/` — sandbox provider: live `boxd` CLI driver plus the
  temp-dir `FakeProvider` used by tests and dry-run.
- `internal/ember/` — the agent: deterministic `FixtureAgent` plus the live
  Meta Model API tool loop (`LiveAgent`) with token/step budgets.
- `internal/manifest/` — `manifest.json` + deterministic `skill.tgz` per
  `contracts/MANIFEST.md`, with version-pin link rewriting.
- `internal/job/` — one leased job end to end: provision → scan → generate →
  publish → destroy (always), with a heartbeat goroutine.
- `fixtures/` — sample fresh and update jobs for dry-run.

## Config

| Env | Default | Notes |
| --- | --- | --- |
| `RUNNER_DRY_RUN` | `true` | `false` enables live boxd + model calls |
| `RUNNER_POLL_URL` / `REGISTRY_BASE_URL` | `http://127.0.0.1:18714` | poll URL wins, registry base is the fallback |
| `DELIVERY_BASE_URL` | registry base | pins reference links; empty keeps them relative |
| `RUNNER_TOKEN` | — | required in live mode (scope `runner`) |
| `RUNNER_POLL_INTERVAL` | `5s` | idle wait between claims |
| `RUNNER_HEARTBEAT_INTERVAL` | `20s` | must beat the 60 s lease |
| `RUNNER_MAX_JOBS` | `0` | `0` = run forever |
| `MUSE_EMBER_MODEL` | `muse-ember-1.1` | |
| `MUSE_EMBER_BASE_URL` | `https://api.meta.ai/v1` | chat-completions endpoint base |
| `MODEL_API_KEY` | — | required in live mode |
| `RUNNER_MAX_INPUT_TOKENS` | `200000` | per-run cost guard |
| `RUNNER_MAX_OUTPUT_TOKENS` | `32000` | per-run cost guard |
| `RUNNER_MAX_TOOL_STEPS` | `120` | per-run cost guard |
| `BOXD_BINARY` | `boxd` | sandbox CLI |
| `BOXD_ORG` / `BOXD_REGION` | active/default | passed as `--org`/`--region` |
| `BOXD_ENV` | — | `K=V,K=V` extra env for sandbox exec |
| `SANDBOX_DELETE_AFTER` | `2h` | safety-net timer on every machine |
| `SANDBOX_VCPU` / `SANDBOX_MEMORY` | `2` / `8G` | one of boxd's fixed sizes |
| `JOB_NAME_PREFIX` | `skillgen` | machine names are `<prefix>-<job>` |

## Protocols

Publish: the registry assigns `version = latest + 1`. The runner reads
latest from `GET /v1/skills/:tag`, embeds next in the manifest, and retries
once on `409 version-mismatch` (a concurrent publish won the race): it
re-reads, rebuilds at the new version, and completes again.

Commit cache: before paying for a sandbox, live mode re-checks the newest
published commit for the tag; an identical `(repo, commit)` fails fast with a
`cache-hit:` marker instead of regenerating.

Self-hash rules (see `internal/manifest/`): the `manifest.json` entry hash
covers the manifest with that entry blanked, and the `skill.tgz` entry is the
builder's preliminary value, since no in-manifest hash can equal the hash of
the bundle embedding it. The registry treats both entries as listing entries
(presence + non-empty bytes, no hash check) and stores the uploaded bytes
verbatim as authoritative (documented in `registry/README.md`).

Github-private jobs need a short-lived installation token in the job source;
the registry does not mint one yet, so those jobs fail fast with a clear
message until the GitHub App lands.

## Status

`go vet` clean, `go test ./...` green, dry-run verified against fixtures and
against a local dev registry (claim → generate → dry-complete). Live boxd
provisioning and live Ember generation runs have not been executed: they need
account credentials and spend money. That step is one credentials export away
(see Quickstart).
