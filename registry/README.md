# Registry

Registry API, skill delivery, GitHub webhooks, and MCP server for skillgen.
Owned by workstream `w/registry`; no other workstream writes here.

Implements [`contracts/API.md`](../contracts/API.md) and serves
[`contracts/MANIFEST.md`](../contracts/MANIFEST.md). Never runs generation
itself — the [runner](../runner/README.md) polls for jobs and publishes
results back here.

Stack: one Cloudflare Worker (TypeScript, zero runtime dependencies) over
D1 (metadata) + R2 (skill objects) + Queues (webhook fan-out). The same app
code runs locally over `node:sqlite` + the filesystem for development.

## Quickstart

No install needed for tests or the dev server (Node 22+ for type stripping
and `node:sqlite`; zero runtime dependencies):

```bash
npm test                    # 32 tests over in-memory adapters, no network
npm run dev                 # dev server on http://127.0.0.1:18714 (state in .dev/)
```

Optional, for typecheck and deploy only:

```bash
npm install                 # typescript, wrangler, workers-types, @types/node
npm run typecheck           # tsc --noEmit
```

Default dev tokens (override via env): `REGISTRY_ADMIN_TOKEN=dev-admin-token`,
`RUNNER_TOKEN=dev-runner-token`, `GITHUB_WEBHOOK_SECRET=dev-webhook-secret`.
Delete `.dev/` to reset local state; never commit it.

Try it:

```bash
curl localhost:18714/health
curl localhost:18714/v1/skills
curl localhost:18714/s/demo/hello/latest/SKILL.md
curl -X POST localhost:18714/mcp -H 'content-type: application/json' \
  -d '{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}'
```

## Layout

- `src/index.ts` — Worker entry (wiring only: D1/R2/Queue bindings).
- `src/app.ts` — route table, auth fan-out, rate limits, error mapping.
- `src/routes/` — `jobs.ts`, `skills.ts`, `github.ts`, `delivery.ts`, `mcp.ts`.
- `src/lib/` — `http.ts` (contract-shaped JSON/errors/paging), `auth.ts`,
  `validate.ts` (tags, sources, manifests, paths), `ratelimit.ts`.
- `src/store/` — `store.ts` (Store/Bucket interfaces), `d1.ts` (D1+R2
  adapters), `memory.ts` (in-memory fakes for tests).
- `src/local/` — dev-only: `sqlite.ts`, `fsbucket.ts`, `dev.ts` (Node APIs;
  never imported by the Worker entry).
- `schema.sql` — D1 schema (also applied to sqlite on dev boot).
- `test/` — `node:test` suites, one file per route area.

## API notes (beyond the contracts)

Runner claim shape (`GET /v1/jobs/next`, runner scope): the leased job plus
its full `source`, `base_version`, and `changed_files`, so the runner can do
the work. List/get views (`jobView`) stay lean and never expose sources.

Runner publish protocol (`POST /v1/jobs/:id/complete`): the registry assigns
`version = latest + 1`. The runner reads the current latest from
`GET /v1/skills/:tag`, embeds that + 1 in its manifest, and retries on `409
version-mismatch`. Every uploaded file except the manifest itself and the
bundle (exceptions below) is verified against the manifest sha256/size
before anything is written; the bytes are stored verbatim under
`skills/<tag>/v<N>/<path>`.

Manifest self-hash exception: a manifest cannot embed the hash of its own
final bytes, so the `manifest.json` entry in `files[]` is a listing entry,
not a verifiable one. The registry requires the entry (per contract) and
requires the uploaded `manifest.json` bytes to parse with matching
tag/version, but skips hash verification for that one file. Verifiers must
do the same.

Bundle-hash exception (same reason, one step out): the `skill.tgz` entry
holds the builder's preliminary value, because no in-manifest hash can
equal the hash of the bundle embedding it. The registry requires the entry
and non-empty bytes but skips hash/size verification for the bundle;
verifiers must do the same and treat the stored bytes as authoritative.

`tag-taken` on complete: a publish to a reserved tag is an update only when
the job targeted that tag or carries a `base_version`; a fresh untargeted
publish to a taken tag collides with `409 tag-taken`.

Job claiming is one atomic `UPDATE ... WHERE id = (SELECT ...)` statement,
so concurrent runners never double-claim; active jobs with an expired lease
(60 s, renewed by heartbeat) return to the pool.

Rate limits (best-effort per isolate, returned as `x-ratelimit-*` headers,
`429` + `retry-after` when exceeded): 120 rpm per IP on reads, 30 rpm per
IP on writes, 10 rpm per IP on the GitHub webhook.

Auth: `RUNNER_TOKEN` (scope `runner`) and `REGISTRY_ADMIN_TOKEN` (scope
`admin`) are env secrets; user tokens live in `tokens` as sha256 hashes and
reach private skills only with a row in `grants`. `GET /health` is the only
extra route outside the contracts.

MCP (`POST /mcp`) is stateless Streamable HTTP per the 2026-07-28 revision:
no sessions, every request answered inline, notifications get `202`.
`read_file` is capped at 512 KiB per call; larger reads go through the
bundle URL from `fetch_bundle_url`.

## Deploy (one credentials step away)

Live Cloudflare deploy has not been executed (out of scope for this build;
needs account credentials). To deploy:

```bash
wrangler d1 create skillgen                    # put the id in wrangler.toml
wrangler d1 execute skillgen --file=schema.sql
wrangler r2 bucket create skillgen-skills
wrangler queues create skillgen-webhooks
wrangler secret put REGISTRY_ADMIN_TOKEN
wrangler secret put RUNNER_TOKEN
wrangler secret put GITHUB_WEBHOOK_SECRET
npm run deploy
```

Cache purges for `/latest/...` on publish are a deploy-time concern: serve
delivery through the CDN hostname with short `max-age=60` (already set) or
call the purge API from the publish path once the zone is known.

## Status

Component builds and tests pass locally (`npm test`: 32/32;
`npm run typecheck`: clean). Live Cloudflare/D1/R2 behavior is exercised via
the sqlite/fs adapters, not against real bindings yet.
