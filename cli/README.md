# CLI

`skillgen` generator CLI and `hstack add` stub installer. Owned by workstream
`w/cli`; no other workstream writes here.

Go module `github.com/shellhaki/skillgen/cli` (stdlib only, no dependencies).
Talks to the registry API only (see `../contracts/API.md`); stub format per
`../contracts/STUB.md`.

## Install

```sh
go install github.com/shellhaki/skillgen/cli/cmd/skillgen@latest
go install github.com/shellhaki/skillgen/cli/cmd/hstack@latest
```

Or from this directory: `go build ./cmd/skillgen ./cmd/hstack`.
Stamp a version with `-ldflags "-X main.version=1.2.3"`.

## skillgen

Submit a generation job and poll it to done:

```sh
skillgen meta/react                    # public repo source
skillgen meta/react --ref v1.0 --private
skillgen https://github.com/meta/react # URL form, /tree/<ref> sets --ref
skillgen ./my-project --tag local/demo # local directory upload
skillgen ./my-project --no-wait        # submit only, print the job id
```

An argument that is an existing directory becomes an `upload` source;
otherwise it must be `<owner>/<repo>` (lowercased) or a GitHub URL.
Flags may come before or after the positional argument.

The default tag is the repo for GitHub sources and `local/<dir-slug>`
for uploads; `--tag` overrides. For update jobs pass `--base-version N`.
Polling backs off from 1s to a 10s cap and gives up after `--timeout`
(default 30m). Progress goes to stderr; the final result goes to stdout
(`--json` prints one JSON object instead).

```sh
skillgen jobs                          # list jobs (newest last page order)
skillgen jobs --tag meta/react --status done
skillgen jobs job_abc123               # show one job
skillgen jobs --cursor <next_cursor>    # next page
```

```sh
skillgen login                 # save a token (prompts on stdin)
skillgen login --token TOKEN   # save a token non-interactively
skillgen logout                # delete the saved token
skillgen status                # token source + registry health
```

Exit codes: 0 success, 1 runtime failure (failed job, unreachable
registry), 2 usage error.

## hstack

Install a skill stub (offline; no token or network needed):

```sh
hstack add meta/react              # project-local install (the default)
hstack add meta/react --global     # install once for all projects (-g too)
hstack add meta/react --agent cursor  # override agent detection
```

`hstack add` is idempotent: re-running refreshes the stub in place.
The stub is exactly the `contracts/STUB.md` format: frontmatter with the
skill name plus live `latest` URLs for `SKILL.md`, `manifest.json`, and
`skill.tgz`. The skill folder/name is the tag with `/` as `-`
(`meta/react` → `meta-react`), per the Agent Skills naming rules.

## Configuration

| Setting | Flag | Env | Default |
|---|---|---|---|
| Registry base | `--registry` | `REGISTRY_BASE_URL` | `http://127.0.0.1:18714` |
| Delivery base | `--delivery-base-url` (hstack) | `DELIVERY_BASE_URL`, else `REGISTRY_BASE_URL` | `http://127.0.0.1:18714` |
| Token | `--token` | `SKILLGEN_TOKEN`, else token file | none |

The token file is `~/.config/skillgen/token` (`$XDG_CONFIG_HOME` honored),
written with mode 0600. Resolution order is flag > env > file.

## Upload rules

Directory snapshots enforce the contract caps client-side: at most 500
files and 2 MiB total. Every file is sha256-hashed (lowercase hex) and
sent as base64; paths are slash-separated, sorted, deterministic.

Skipped: symlinks and non-regular files; ignored directories (`.git`,
`.hg`, `.svn`, `.bzr`, `node_modules`, `vendor`, `.dev`, `target`,
`dist`, `build`, `out`, `.next`, `.nuxt`, `.turbo`, `.parcel-cache`,
`__pycache__`, `.venv`, `venv`, `.tox`, `coverage`, `.nyc_output`,
`.idea`, `.vscode`); `.env` and `.env.*` files (never sweep up secrets);
`.DS_Store` / `Thumbs.db`.

## Agent detection table

Researched against vendor docs, December 2026. `<name>` is the skill
folder from the tag. The Agent Skills open standard
([agentskills.io](https://agentskills.io)) defines the `SKILL.md` format;
`.agents/skills` is the neutral location most harnesses also read.

| `--agent` | Project-local install | Global install | Detection signal |
|---|---|---|---|
| `claude` | `.claude/skills/<name>/` | `~/.claude/skills/<name>/` | `.claude/` dir |
| `cursor` | `.cursor/skills/<name>/` | `~/.cursor/skills/<name>/` | `.cursor/` dir, `.muserules` |
| `codex` | `.agents/skills/<name>/` | `$CODEX_HOME/skills/<name>/` (`~/.codex/skills`) | `.codex/` dir, `$CODEX_HOME` |
| `opencode` | `.opencode/skills/<name>/` | `~/.config/opencode/skills/<name>/` | `.opencode/` dir, `opencode.json[c]` |
| `gemini` | `.gemini/skills/<name>/` | `~/.gemini/skills/<name>/` | `.gemini/` dir |
| `copilot` | `.github/skills/<name>/` | `~/.copilot/skills/<name>/` | `.github/` dir |
| `agents` | `.agents/skills/<name>/` | `~/.agents/skills/<name>/` | `.agents/` dir, else fallback |

Detection order for `--agent auto` (the default):

1. Walk from the working directory upward; the nearest ancestor level
   holding a marker wins, markers in table order within a level. The
   install root is that ancestor.
2. Home-level config signals in table order (`~/.claude`, `~/.cursor`,
   `$CODEX_HOME/skills` or `~/.codex/skills`, `$XDG_CONFIG_HOME/opencode`
   or `~/.config/opencode`, `~/.gemini`, `~/.copilot`,
   `~/.agents/skills`); the install root is the working directory.
3. Fallback: `agents`, installed under the working directory.

`--agent <id>` skips detection. `--global` keeps the detected (or
overridden) agent but writes to its global directory.

Notes: Cursor also reads `.agents/skills` and (for compatibility)
`.claude`/`.codex` skill folders; Codex reads `.agents/skills` from the
working directory up to the repo root plus `/etc/codex/skills`;
OpenCode accepts its own plus `.claude` and `.agents` folders at both
levels; Copilot also reads `.claude/skills` and `.agents/skills`.
`hstack` writes each harness's own primary location.

## API grounding

Client behavior follows the registry implementation as observed, not just
the contracts: `POST /v1/jobs` returns 201 `{job_id}`; job views are lean
(`{job_id, status, tag, error}` plus `version`/`manifest` only on done)
and carry no source; uploads enforce 500 files / 2 MiB decoded bytes;
errors are `{error:{code,message}}`; `/v1/jobs` paging is `{items,
next_cursor}` with a fixed server page size; `GET /health` is the only
non-contract route. Verified live against `npm run dev` (submit,
poll-to-done, failed-job, list/get, delivery fetch).

## Develop

```sh
gofmt -l .          # must print nothing
go vet ./...
go test ./...       # add -race for the full gate
```
