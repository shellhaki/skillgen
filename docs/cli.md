# CLI

Two tools, one module: `skillgen` submits generation jobs and polls their
status, while `hstack add` installs skill stubs. Both talk to the registry
API only. Exact flags and the per-agent install table live in the CLI's own
README (`cli/`); this page covers the behavior the contracts guarantee.

## Install

Go module `github.com/shellhaki/skillgen/cli` (frozen path):

```sh
go install github.com/shellhaki/skillgen/cli@latest
```

Run `skillgen --help` and `hstack add --help` for the full reference.

## Generating skills

`skillgen` submits a job and polls `GET /v1/jobs/:id` until the job is `done`
or `failed`. A job needs a source:

- A public repo: cloned at a pinned commit inside the sandbox.
- A private repo: same, with a short-lived installation token.
- A local directory (`upload` source): snapshotted and sent with the job,
  capped at 500 files / 2 MiB total.

Submitting is a write, so it needs `Authorization: Bearer <token>` with a
user token minted on the dashboard. Re-running against an unchanged commit
reuses the published skill via the commit cache; changed files become a
diff-only update job. See [Runner](runner.md) and
[Registry API](registry-api.md).

## Installing stubs

```sh
hstack add meta/react          # project-local install (the default)
hstack add meta/react --global # install once for all projects (-g works too)
hstack add meta/react --agent cursor  # override agent detection
```

Contract guarantees, whatever agent you use:

- Default install is project-local, so the skill applies to the current
  project. `--global` / `-g` installs once for all projects for that agent.
- Exact paths per agent harness and the detection order are owned and
  documented by the CLI; `--agent` overrides detection.
- `hstack add` is idempotent: re-running refreshes the stub in place.
- The stub never embeds skill content. Fetching the live skill needs no
  token for public skills; private skills send
  `Authorization: Bearer <token>`.

See [Skill stubs](stubs.md) for the stub format.

## Auth

Public reads need no auth. Job submission and every other write need a bearer
token; private skill reads need a token with a grant. Tokens are minted on
the dashboard and passed per the CLI's `--help` (flag or environment). Never
commit tokens; the repo's `.env` file is git-ignored for this reason.
