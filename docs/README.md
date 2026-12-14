# Docs

Documentation source of truth for Hstack Skillgen, rendered by the web app.
Owned by workstream `w/docs`; no other workstream writes here.

Every claim in these pages must match `../contracts/`. If a contract and a
page disagree, the contract wins and the page is a bug — file it against
`w/docs`. Behavior owned by another workstream (exact CLI flags beyond the
stub contract, dashboard layout, registry rate limits) is described only at
the level the contracts pin down, with a pointer to that component's README.

## Pages

`nav.json` is the ordered page manifest the web renderer consumes: each entry
has a `slug`, a `title` matching the page's first `#` heading, and a `file`.
Every Markdown page except this README must be listed there exactly once.

| Slug | File | What it covers |
| --- | --- | --- |
| getting-started | `getting-started.md` | 5-minute tour of the whole system |
| concepts | `concepts.md` | Skills, tags, versions, stubs, jobs |
| cli | `cli.md` | `skillgen` CLI and `hstack add` usage |
| stubs | `stubs.md` | Stub format and install semantics |
| registry-api | `registry-api.md` | REST API reference |
| delivery | `delivery.md` | Skill file delivery and caching |
| manifest | `manifest.md` | `manifest.json`, R2 layout, bundles |
| runner | `runner.md` | Generation job runner operations |
| github | `github.md` | GitHub linking, webhooks, private repos |
| mcp | `mcp.md` | MCP server for agents |
| dashboard | `dashboard.md` | Web app and dashboard guide |
| self-hosting | `self-hosting.md` | Deploying registry, runner, and web |
| troubleshooting | `troubleshooting.md` | Errors, FAQ, getting unstuck |

## Conventions

- One `#` title per page, matching `nav.json`.
- Links between pages are relative (`concepts.md`, `concepts.md#tags`).
- `REGISTRY_BASE_URL` and `DELIVERY_BASE_URL` are always written as
  placeholders, never as real hosts, except when quoting `.env.example`.
- No secrets or credential values anywhere in these pages.
- Code samples show request/response shapes from `../contracts/API.md` only;
  nothing invented.

## Checks

Zero dependencies; Node 18+ is enough.

```sh
npm test      # validate nav, links, fences, contract coverage, no secrets
npm run preview
# serves this directory on http://127.0.0.1:18716 for local review
```

`preview` serves the raw Markdown for review convenience. Real rendering
(Next.js, Tailwind, shadcn) is owned by `w/web`; see `../apps/web/README.md`.
