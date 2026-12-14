# Skill manifest and versioning contract

Frozen. Every published skill version has exactly one manifest.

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
- Hashes are lowercase hex sha256 of exact bytes.

## R2 layout

Objects live under `skills/<tag>/v<N>/<path>` only. `latest` is resolved by the
Worker from D1, never stored as duplicate objects.

## Version pinning (no mixed reads)

The published root `SKILL.md` links references with absolute versioned URLs
(`.../v:N/...`), written at publish time. An agent starting from `latest` still
reads one consistent version even if a publish lands mid-read.

## Cache rules

- `/v:N/...`: immutable, `max-age=31536000, immutable`.
- `/latest/...`: `max-age=60`, purged on every publish of that tag.

## Bundle

`skill.tgz`: gzip tar of the skill directory (manifest included), built
deterministically (sorted entries, fixed mtime) so identical content hashes
identically.
