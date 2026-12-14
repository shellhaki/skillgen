# Web app

Marketing site, web dashboard, and docs renderer. Owned by workstream `w/web`;
no other workstream writes here.

Stack: Next.js App Router with static export, Tailwind, shadcn. Talks to the
registry API only (see `../../contracts/API.md`). Docs render from
`../../docs/` at build time with a sample fallback.
