# Hstack Skillgen

Read a codebase once, turn it into agent skills. Skills live in a registry,
stay fresh through diff-only regeneration, and reach agents as tiny stubs that
fetch the latest version on demand.

This repo holds the full system: CLI, registry backend, delivery server,
sandbox runner, website and dashboard, docs, and brand.

## Layout

- `contracts/` — frozen cross-component contracts. Read these before touching anything.
- `apps/web/` — marketing site, web dashboard, docs renderer (Next.js).
- `cli/` — `skillgen` generator CLI and `hstack add` stub installer (Go).
- `registry/` — registry API, skill delivery, webhooks, MCP server (Cloudflare Workers).
- `runner/` — generation job runner: boxd sandboxes plus the Muse Ember agent (Go).
- `docs/` — documentation source of truth (Markdown).
- `brand/` — logo kit, lockups, icons, brand tokens.

## Quickstart

Each component has its own README. Start with `docs/` for concepts, then the
component you want to run. Copy `.env.example` to `.env` and fill in secrets;
never commit `.env`.

## Status

Built in one shot, December 2026. Component builds and tests pass locally (see
each README), except `cli/`, which is still scaffold-only: no implementation
landed for it. Live Cloudflare deploy and live boxd/Ember generation runs have
not been executed yet; see `registry/README.md` and `runner/README.md`.

## License

AGPL-3.0-only. See `LICENSE`.
