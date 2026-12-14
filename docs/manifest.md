# Manifests and bundles

Every published skill version has exactly one manifest. It is the integrity
root agents and tooling verify against.

## manifest.json

```json
{
  "skill": "vscode",
  "tag": "microsoft/vscode",
  "version": 42,
  "source_repo": "microsoft/vscode",
  "source_commit": "abc123...",
  "generated_at": "2026-12-15T00:00:00Z",
  "generator": {"model": "muse-ember-1.1", "runner": "skillgen-runner/0.1.0"},
  "entry": "SKILL.md",
  "bundle": "skill.tgz",
  "files": [{"path": "SKILL.md", "size": 1234, "sha256": "..."}]
}
```

- `files[]` lists every file including the bundle itself and this manifest.
- Hashes are lowercase hex sha256 of the exact bytes served.
- `entry` is the root skill file; `bundle` is the whole-skill archive.

Fetch it at `/s/:tag/latest/manifest.json` or `/s/:tag/v:N/manifest.json`;
see [Skill delivery](delivery.md).

## R2 layout

Objects live under `skills/<tag>/v<N>/<path>` only. `latest` is resolved by
the Worker from D1, never stored as duplicate objects — there is exactly one
copy of each versioned file.

## Version pinning

At publish time the root `SKILL.md` is rewritten so reference links are
absolute versioned URLs (`.../v:N/...`). Pinning is what makes reads
consistent: see [Skill delivery](delivery.md#no-mixed-reads).

## Bundle

`skill.tgz` is a gzip tar of the skill directory (manifest included), built
deterministically — sorted entries, fixed mtime — so identical content hashes
identically. It is the one-request alternative to fetching files
individually.
