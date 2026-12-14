# MCP server

Agents that speak the Model Context Protocol can read skills without
learning delivery URLs. The MCP endpoint is Streamable HTTP on the same
Worker as the API and delivery:

`POST /mcp` (JSON-RPC): `tools/list`, `tools/call`.

## Tools

- `list_skills` — list skill tags with latest version metadata (same
  visibility rules as `GET /v1/skills`).
- `get_manifest` — fetch a tag's manifest: versions, hashes, source commit.
- `read_file` — read one skill file, versioned or latest.
- `fetch_bundle_url` — get the `skill.tgz` URL for a one-request fetch.

Visibility matches delivery exactly: public skills read freely, private
skills require a bearer token with a grant.

## Pointing a client at it

Point any Streamable-HTTP MCP client at the registry's `/mcp` URL. Private
skills authenticate the same way as the API, with a user token minted on the
dashboard. Start with `list_skills` to discover tags, `get_manifest` to pin
a version, then `read_file` for only the files the task needs — the same
fetch-as-needed pattern as [stubs](stubs.md).
