# Web app

Marketing site, web dashboard, and docs renderer. Owned by workstream `w/web`;
no other workstream writes here.

Stack: Next.js App Router with static export, Tailwind, shadcn. Talks to the
registry API only (see `../../contracts/API.md`). Docs render from
`../../docs/` at build time with a sample fallback.

## Quickstart

```bash
npm install
npm test                    # node:test suites, no network
npm run dev                 # http://127.0.0.1:18712
```

Build the static site and preview it (same port):

```bash
npm run build               # prebuild syncs brand assets; emits out/
npm run preview             # serves out/ on http://127.0.0.1:18712
```

Copy `.env.example` to `.env` to point the dashboard at a registry. Default is
the local registry dev server (`http://127.0.0.1:18714`, see
`../../registry/README.md`); production uses `https://registry.skillgen.dev`.

## Layout

- `app/page.jsx` — marketing home.
- `app/docs/` — docs index + `[slug]` renderer (`generateStaticParams` from
  `docs/nav.json`; `lib/sample-docs.js` fallback when `docs/` is missing).
- `app/dashboard/` — skills browser, `skill?tag=`, `jobs`, `job?id=` (polls to
  terminal status), `submit` (github-public jobs), `tokens` (browser-local
  token setup). Query-param detail routes keep the static export complete.
- `components/ui.jsx` — shadcn-style primitives (Button, Card, Input, Badge…).
- `components/chrome.jsx` — header, footer, brand lockup per `brand/USAGE.md`.
- `lib/registry.js` — registry client (contract error/paging shapes) plus
  clearly labeled demo data shown only when the registry is unreachable.
- `lib/docs.js` — build-time docs loader (server-only).
- `lib/site.js` — site metadata, registry/delivery base URLs, nav.
- `styles/` — `globals.css` (Tailwind v4 + docs prose) and generated
  `tokens.css` (do not edit; see below).
- `scripts/sync-brand.mjs` — copies `brand/` SVG/PNG masters to `public/` and
  regenerates `styles/tokens.css` from `brand/tokens.json` (runs on predev and
  prebuild).
- `scripts/serve.mjs` — zero-dependency static server for `out/` (+ `/healthz`).
- `test/` — `node:test` suites: docs loader, registry client, brand sync, routes.

## Theme and brand

Light by default with a `prefers-color-scheme` dark scheme, both derived from
`brand/tokens.json`. Light pages use the full-color horizontal lockup; dark
uses the mono mark in white. Body text is ink, never ember, on light
backgrounds. Minimum sizes and clearspace follow `brand/USAGE.md`.

## Dashboard behavior

- Public browsing (skills list, skill detail, jobs) sends no auth unless a
  token is saved; private skills render only for tokens with a grant.
- Writes (submit, reserve) need a token, saved via Dashboard → Set token and
  stored only in `localStorage`. No token-mint endpoint exists in the API
  contract, so the UI does not fake one — it documents the local dev token
  (`dev-admin-token`) and the `Authorization: Bearer` shape.
- Job pages poll `GET /v1/jobs/:id` every 5s until `done`/`failed` and render
  the full `queued → … → done` lifecycle.
- When the registry is unreachable, list pages show labeled demo data instead
  of failing blank; detail pages show the contract error (`code: message`).

## Status

`npm test` and `npm run build` pass locally. The dashboard is exercised against
stub/error shapes in tests, not against a live registry yet; docs render from
the real `docs/` source with every nav page statically generated.
