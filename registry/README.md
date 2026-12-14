# Registry

Registry API, skill delivery, GitHub webhooks, MCP server. Owned by
workstream `w/registry`; no other workstream writes here.

Cloudflare Workers + D1 + R2 (+ Queues for webhooks). Implements
`../contracts/API.md` and serves `../contracts/MANIFEST.md`.
