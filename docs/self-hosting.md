# Self-hosting

Three deployables: the registry Worker (API, delivery, webhooks, MCP), the
runner binary (anywhere with `boxd`), and the web static export. Copy
`.env.example` to `.env` and fill in secrets; never commit `.env`.

## Suggested order

1. Provision Cloudflare: D1 database, R2 bucket, webhook queue. Note the
   IDs for the environment below.
2. Deploy the registry Worker (`registry/`, npm name
   `@hstack/skillgen-registry`). Public reads should work with no auth.
3. Deploy the web app (`apps/web`, npm name `@hstack/skillgen-web`) pointed
   at your registry and delivery URLs.
4. Run the runner in dry-run mode first (`RUNNER_DRY_RUN=true`), then with
   real credentials for boxd and the model API.
5. Create the GitHub App/OAuth credentials, set the webhook secret in both
   places, and link a repo from the dashboard.

Live Cloudflare deploys and live boxd/Ember runs have not been executed yet;
each component's README documents the exact commands so this stays a
credentials step.

## Environment

| Variable | Used by | Purpose |
| --- | --- | --- |
| `REGISTRY_BASE_URL` | all | Public registry base, e.g. `https://registry.skillgen.dev` |
| `DELIVERY_BASE_URL` | cli, web, stubs | Public delivery base, e.g. `https://cdn.skillgen.dev` |
| `CLOUDFLARE_ACCOUNT_ID` | registry | Account that owns Workers, D1, R2 |
| `CLOUDFLARE_API_TOKEN` | registry | Deploy token |
| `R2_BUCKET` | registry | Skill objects (`skills/<tag>/v<N>/<path>`) |
| `D1_DATABASE_ID` | registry | Metadata: skills, versions, jobs, users, tokens, grants |
| `QUEUE_WEBHOOKS` | registry | Webhook queue |
| `REGISTRY_ADMIN_TOKEN` | registry | Admin bootstrap token |
| `RUNNER_TOKEN` | registry, runner | `runner`-scope token for claim/heartbeat/complete |
| `GITHUB_APP_ID` | registry, runner | GitHub App for private clones |
| `GITHUB_APP_PRIVATE_KEY` | registry | Signs installation tokens; never leaves the server |
| `GITHUB_WEBHOOK_SECRET` | registry | HMAC secret for push webhooks |
| `GITHUB_OAUTH_CLIENT_ID` | registry, web | Dashboard GitHub login |
| `GITHUB_OAUTH_CLIENT_SECRET` | registry | Dashboard GitHub login |
| `MODEL_API_KEY` | runner | Meta Model API key for generation |
| `MUSE_EMBER_MODEL` | runner | Generation model (`muse-ember-1.1`) |
| `MUSE_EMBER_BASE_URL` | runner | Model API base URL |
| `BOXD_TOKEN` | runner | Sandbox provisioning token |
| `BOXD_ORG` | runner | Sandbox org |
| `BOXD_REGION` | runner | Sandbox region (optional) |
| `RUNNER_POLL_URL` | runner | Registry to poll (defaults to `REGISTRY_BASE_URL`) |
| `RUNNER_DRY_RUN` | runner | `true` default: no sandboxes, no model calls |
| `NEXT_PUBLIC_REGISTRY_URL` | web | Registry URL baked into the static export |
| `NEXT_PUBLIC_DELIVERY_URL` | web | Delivery URL baked into the static export |

## Notes

- Delivery is served by the registry Worker and CDN-cached, so one Worker
  deploy covers both API and `/s/...` routes.
- The runner needs no inbound network: it polls `GET /v1/jobs/next` and
  heartbeats over HTTPS.
- Rotate `RUNNER_TOKEN`, `REGISTRY_ADMIN_TOKEN`, and `GITHUB_WEBHOOK_SECRET`
  like passwords; the registry stores only token hashes.
