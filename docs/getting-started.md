# Getting started

Skillgen reads a codebase once and turns it into an agent skill. Skills live
in a registry, stay fresh through diff-only regeneration, and reach agents as
tiny stubs that fetch the latest version on demand. Start with
[Concepts](concepts.md) if you want the mental model first.

## The three paths

**Use a skill.** Install a stub with `hstack add`, then your agent fetches the
live skill itself. See [Skill stubs](stubs.md) and [CLI](cli.md).

```sh
hstack add meta/react
```

**Generate a skill.** Point the CLI at a repo or a local directory. The
registry queues a job, the runner generates the skill in a sandbox, and the
new version appears under your tag. See [CLI](cli.md) and [Runner](runner.md).

**Browse and manage.** The dashboard lists public skills, shows job status,
mints tokens, and links GitHub repos for automatic updates. See
[Dashboard](dashboard.md).

## Five-minute tour

1. Install a stub for a public skill: `hstack add meta/react`.
2. Read the stub. It points at two live URLs: the current `SKILL.md` and the
   `manifest.json` with versions, hashes, and the source commit.
3. Fetch the manifest to see exactly which version you would read and which
   commit it was generated from. See [Skill delivery](delivery.md).
4. Make your own skill: submit a generation job for a repo you care about,
   poll its status until it is `done`, then install your tag's stub.
5. Push to a linked repo later and Skillgen regenerates only what changed.
   See [GitHub integration](github.md).

## What you need

- To install stubs: the `hstack` CLI. No account, no token for public skills.
- To generate skills or read private ones: a registry account and a user
  token, minted on the dashboard. Writes always need
  `Authorization: Bearer <token>`. See [Registry API](registry-api.md).
- To run the system yourself: Cloudflare (Workers, D1, R2) for the registry
  and delivery, plus any machine with `boxd` for the runner. See
  [Self-hosting](self-hosting.md).

## Honest limits

Live Cloudflare deploys, live boxd provisioning, and live generation runs
have not been executed yet; every component ships with config, dry-run or
fixture modes, tests, and docs so those runs are one credentials step away.
Private skills need a token with a grant on both the API and delivery.
