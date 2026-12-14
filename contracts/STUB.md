# Skill stub contract

Frozen. An installed skill is only this stub; the real skill is fetched.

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

- `description` stays broad and stable across versions so routing does not churn.
- The stub never embeds skill content and never changes after install.

## Install semantics

- Default: project-local install, so the skill applies to the current project.
- `--global` / `-g`: install once for all projects for that agent.
- Exact paths per agent harness are researched and owned by the CLI
  (`cli/` documents the table and the detection order; `--agent` overrides).
- `hstack add` is idempotent: re-running refreshes the stub in place.
