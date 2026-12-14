# Dashboard

The web app (`apps/web`, owned by `w/web`) bundles the marketing site, the
dashboard, and the docs renderer you are reading through. This page covers
what the dashboard does; layout and component details live in its README.

## Stack and data flow

Next.js App Router with static export, Tailwind, shadcn. It talks to the
registry API only — every dashboard action is one of the calls in
[Registry API](registry-api.md). These docs render from this directory at
build time, with a sample fallback when the source is unavailable. The theme
consumes `tokens.json` from `brand/`.

## What you can do there

- Browse public skills and their versions (the `GET /v1/skills` listing and
  per-tag metadata).
- Submit generation jobs and follow their status from `queued` to `done`.
- Mint user tokens for CLI writes and private reads. Treat tokens like
  passwords.
- Reserve tags before the first publish.
- Link GitHub repos via OAuth so pushes enqueue diff jobs automatically.
  See [GitHub integration](github.md).
- Manage private skills and their grants: who may read what, on the API and
  delivery alike.

## Auth model in the UI

Public browsing needs no login. Anything that writes — submitting jobs,
reserving tags, managing tokens and grants — signs in and uses a bearer
token behind the scenes, exactly as the API describes. Private skill files
and manifests render only for tokens with a grant.
