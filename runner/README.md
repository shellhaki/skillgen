# Runner

Generation job runner: polls the registry, provisions one boxd sandbox per job,
runs the Muse Ember agent, publishes the skill, destroys the sandbox. Owned by
workstream `w/runner`; no other workstream writes here.

Go module `github.com/shellhaki/skillgen/runner`. Dry-run by default; see
`../contracts/ARCHITECTURE.md` for the job lifecycle.
