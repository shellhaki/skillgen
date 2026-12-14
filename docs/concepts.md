# Concepts

The whole system in one page. Each section links to the reference that pins
it down.

## Skills

A skill is a versioned directory of Markdown (plus assets) that teaches an
agent how to work with something — usually a codebase. Every published skill
version has exactly one `manifest.json`; see
[Manifests and bundles](manifest.md).

## Tags

A tag names a skill and never moves between skills:

- Repo skills: `<owner>/<repo>` lowercased, e.g. `meta/react`.
- Local skills: `local/<name>` slugified.

First publish reserves a tag; publishing to a taken tag returns
`409 tag-taken`. You can also reserve a tag before the first publish. Tags
are addressed in URLs as `:tag`, e.g. `/v1/skills/meta/react`.

## Versions

Each publish creates version `N+1`. Files are served versioned
(`/s/:tag/v:N/<path>`, immutable, cached for a year) and floating
(`/s/:tag/latest/<path>`, cached for 60 seconds, purged on publish). See
[Skill delivery](delivery.md).

A skill root `SKILL.md` links its references with absolute versioned URLs, so
an agent starting from `latest` still reads one consistent version even if a
publish lands mid-read. There are no mixed reads.

## Stubs

An installed skill is only a stub: frontmatter plus the live URLs to fetch.
The stub never embeds skill content and never changes after install, and its
description stays broad and stable so agent routing does not churn. See
[Skill stubs](stubs.md).

## Jobs

Generation is asynchronous. Submitting work creates a job that moves through:

`queued → claimed → provisioning → scanning → generating → publishing → done`

with `failed` reachable from any state. The runner holds a lease via
heartbeat; an expired lease returns the job to `queued`. Job sources are
`github-public`, `github-private`, and `upload`. Update jobs carry a
`base_version` plus a changed-file list so the agent reviews only what
changed. See [Runner](runner.md).

## Visibility

Public skills read freely; private skills require a bearer token with a
grant, on the API and delivery alike. User tokens are minted on the
dashboard; the runner uses a `runner`-scoped token. See
[Registry API](registry-api.md).

## Freshness without waste

Three guards keep regeneration cheap: a commit cache reuses the published
skill for an identical `(repo, commit)`, pushes and local re-runs regenerate
diff-only, and per-run token caps bound every generation. Every sandbox also
gets a delete-after timer plus explicit destroy. See [Runner](runner.md).
