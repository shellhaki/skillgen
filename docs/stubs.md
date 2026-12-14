# Skill stubs

An installed skill is only a stub; the real skill is fetched live. Install
one with `hstack add <tag>` as described in [CLI](cli.md).

## Stub SKILL.md format

```markdown
---
name: <skill>
description: <broad, stable description, e.g. usage instructions for VS Code>
---

# <skill> (skillgen stub)

This skill is served live. Fetch the current root skill, then only the
references the task needs:

<DELIVERY_BASE_URL>/s/<tag>/latest/SKILL.md

Manifest (versions, hashes, source commit):

<DELIVERY_BASE_URL>/s/<tag>/latest/manifest.json

One-request alternative: `<DELIVERY_BASE_URL>/s/<tag>/latest/skill.tgz`.
Private skill: send your skillgen token as `Authorization: Bearer <token>`.
```

Rules that keep stubs tiny and routing stable:

- `description` stays broad and stable across versions so routing does not
  churn.
- The stub never embeds skill content and never changes after install.
  Freshness comes from `latest` URLs, not from re-installing.

## Install semantics

- Default: project-local install, so the skill applies to the current
  project.
- `--global` / `-g`: install once for all projects for that agent.
- Exact paths per agent harness are researched and owned by the CLI, which
  documents the table and the detection order; `--agent` overrides.
- `hstack add` is idempotent: re-running refreshes the stub in place.

## Reading a stubbed skill

1. Fetch `<DELIVERY_BASE_URL>/s/<tag>/latest/SKILL.md` for the current root.
2. Fetch only the references the task needs; they carry absolute versioned
   URLs, so the read stays on one consistent version. See
   [Skill delivery](delivery.md).
3. In doubt about what changed, compare
   `<DELIVERY_BASE_URL>/s/<tag>/latest/manifest.json` against the version
   you read before. See [Manifests and bundles](manifest.md).

Public skills need no token to fetch. Private skills send the skillgen token
as `Authorization: Bearer <token>` on every delivery request.
