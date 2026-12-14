# GitHub integration

GitHub keeps repo skills fresh: link a repo once, and every push regenerates
only what changed. Private repos work too, without ever storing passwords.

## Linking a repo

Linking happens on the dashboard via GitHub OAuth. The registry stores
installation refs, never user passwords. Each linked repo maps to one skill
tag, so pushes know exactly which skill to update. See
[Dashboard](dashboard.md).

## Push webhooks

- `POST /v1/github/webhook` accepts push events only and verifies HMAC with
  `GITHUB_WEBHOOK_SECRET`.
- Each verified push enqueues one diff job per linked skill, carrying the new
  commit plus the changed-file list.

Because update jobs carry `base_version` plus changed files, the agent
reviews only those files and the previous manifest instead of re-reading the
whole repo. See [Runner](runner.md).

## Private repos

Private-repo jobs run like public ones, except the sandbox clones with a
short-lived installation token issued from the stored installation ref. The
skill content it produces is published under the tag's normal visibility
rules.

## Keeping it cheap

Unchanged pushes resolve through the commit cache: an identical
`(repo, commit)` reuses the published skill without running the agent at all.
Only genuinely new commits spend generation tokens, and per-run caps bound
each of those runs.
