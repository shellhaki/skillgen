# Skill delivery

Delivery serves published skill files over plain HTTPS, from the same Worker
as the API, CDN-cached. These are the URLs inside every
[stub](stubs.md).

## Routes

- `GET /s/:tag/latest/<path>` → the current version's file. Short cache,
  purged on every publish of that tag.
- `GET /s/:tag/v:N/<path>` → an immutable versioned file. Long cache.
- `GET /s/:tag/latest/manifest.json` and `/s/:tag/v:N/manifest.json` →
  the version manifest. See [Manifests and bundles](manifest.md).
- `GET /s/:tag/latest/skill.tgz` → the whole-skill bundle in one request.

`<path>` is a path inside the skill, e.g. `SKILL.md` or
`references/auth.md`.

## Cache rules

- `/v:N/...`: immutable, `max-age=31536000, immutable`.
- `/latest/...`: `max-age=60`, purged on every publish of that tag.

After a publish, `latest` converges within about a minute; versioned URLs
never change, so cache them forever.

## No mixed reads

The published root `SKILL.md` links its references with absolute versioned
URLs (`.../v:N/...`), written at publish time. An agent starting from
`latest` therefore reads one consistent version even if a publish lands
mid-read: follow the links you were given and you cannot straddle versions.

## Auth

Public skills need no token. Private skills require a bearer token with a
grant on delivery exactly as on the API:

```sh
curl -H "Authorization: Bearer <token>" \
  <DELIVERY_BASE_URL>/s/acme/internal/latest/SKILL.md
```
