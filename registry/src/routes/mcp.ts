// MCP server over Streamable HTTP: one POST endpoint, JSON-RPC 2.0 bodies,
// stateless (no sessions, every request answered inline). Methods:
// initialize, ping, tools/list, tools/call. Notifications (no id) get 202
// with an empty body. Tools: list_skills, get_manifest, read_file,
// fetch_bundle_url. Same visibility rules as delivery.

import { json } from "../lib/http.ts";
import { canReadTag } from "../lib/auth.ts";
import { normalizeDeliveryPath, normalizeTag } from "../lib/validate.ts";
import { objectKey } from "../store/store.ts";
import type { AppContext, Route } from "./ctx.ts";

export const mcpRoutes: Route[] = [{ method: "POST", pattern: /^\/mcp$/, handler: mcp }];

const PROTOCOL_VERSION = "2026-07-28";
const SERVER_INFO = { name: "skillgen-registry", version: "0.1.0" };

interface JsonRpcRequest {
  jsonrpc?: unknown;
  id?: unknown;
  method?: unknown;
  params?: unknown;
}

const TOOLS = [
  {
    name: "list_skills",
    description: "List public skill tags with latest version metadata. Optional q filters by tag substring.",
    inputSchema: {
      type: "object",
      properties: { q: { type: "string" }, cursor: { type: "string" } },
      additionalProperties: false,
    },
  },
  {
    name: "get_manifest",
    description: "Get a skill version manifest (versions, hashes, source commit). Version defaults to latest.",
    inputSchema: {
      type: "object",
      properties: { tag: { type: "string" }, version: { type: "number" } },
      required: ["tag"],
      additionalProperties: false,
    },
  },
  {
    name: "read_file",
    description: "Read one file from a skill version. Version defaults to latest.",
    inputSchema: {
      type: "object",
      properties: { tag: { type: "string" }, path: { type: "string" }, version: { type: "number" } },
      required: ["tag", "path"],
      additionalProperties: false,
    },
  },
  {
    name: "fetch_bundle_url",
    description: "Get the one-request skill.tgz download URL for a skill version. Version defaults to latest.",
    inputSchema: {
      type: "object",
      properties: { tag: { type: "string" }, version: { type: "number" } },
      required: ["tag"],
      additionalProperties: false,
    },
  },
];

async function mcp(req: Request, ctx: AppContext): Promise<Response> {
  let body: JsonRpcRequest;
  try {
    body = (await req.json()) as JsonRpcRequest;
  } catch {
    return rpcError(null, -32700, "Parse error: body is not JSON");
  }
  if (body.jsonrpc !== "2.0" || typeof body.method !== "string") {
    return rpcError(body.id ?? null, -32600, "Invalid Request: need JSON-RPC 2.0 {method}");
  }
  // Notification: no id, nothing to answer.
  if (body.id === undefined || body.id === null) {
    if (body.method === "notifications/initialized") return new Response(null, { status: 202 });
    return new Response(null, { status: 202 });
  }
  const id = body.id;
  const params = (body.params ?? {}) as Record<string, unknown>;
  try {
    switch (body.method) {
      case "initialize":
        return rpcOk(id, {
          protocolVersion: PROTOCOL_VERSION,
          capabilities: { tools: {} },
          serverInfo: SERVER_INFO,
          instructions: "Query the skillgen skill registry. Start with list_skills, then get_manifest.",
        });
      case "ping":
        return rpcOk(id, {});
      case "tools/list":
        return rpcOk(id, { tools: TOOLS });
      case "tools/call":
        return rpcOk(id, await callTool(params, ctx, req));
      default:
        return rpcError(id, -32601, `Method not found: ${body.method}`);
    }
  } catch (err) {
    if ((err as { status?: number }).status === 404) {
      return rpcError(id, -32004, (err as Error).message);
    }
    if ((err as { status?: number }).status === 403) {
      return rpcError(id, -32003, (err as Error).message);
    }
    if ((err as { code?: string }).code) {
      return rpcError(id, -32602, (err as Error).message);
    }
    throw err;
  }
}

async function callTool(
  params: Record<string, unknown>,
  ctx: AppContext,
  req: Request,
): Promise<{ content: Array<{ type: string; text: string }>; isError?: boolean }> {
  const name = params.name;
  const args = (params.arguments ?? {}) as Record<string, unknown>;
  if (typeof name !== "string") throw toolError("tool name is required");
  switch (name) {
    case "list_skills": {
      const q = typeof args.q === "string" ? args.q : "";
      const skills = await ctx.store.listSkills(q);
      const items = [];
      for (const skill of skills.slice(0, 50)) {
        if (!(await canReadTag(ctx.auth, ctx.store, skill.tag, skill.visibility))) continue;
        const latest = await ctx.store.latestVersion(skill.tag);
        items.push({ tag: skill.tag, latest_version: latest?.v ?? null });
      }
      return text(JSON.stringify({ skills: items }, null, 2));
    }
    case "get_manifest":
    case "read_file":
    case "fetch_bundle_url": {
      if (typeof args.tag !== "string") throw toolError("tag is required");
      const tag = normalizeTag(args.tag);
      const skill = await ctx.store.getSkill(tag);
      if (!skill) throw toolError(`unknown skill tag ${tag}`, 404);
      if (!(await canReadTag(ctx.auth, ctx.store, tag, skill.visibility))) {
        throw toolError("private skill: bearer token with a grant required", 403);
      }
      const wanted = args.version;
      const versionRow =
        typeof wanted === "number"
          ? await ctx.store.getVersion(tag, wanted)
          : await ctx.store.latestVersion(tag);
      if (!versionRow) throw toolError(`skill ${tag} has no published versions yet`, 404);
      if (name === "get_manifest") {
        return text(JSON.stringify(JSON.parse(versionRow.manifest_json), null, 2));
      }
      if (name === "fetch_bundle_url") {
        return text(bundleUrl(req, ctx, tag, versionRow.v));
      }
      if (typeof args.path !== "string") throw toolError("path is required");
      const path = normalizeDeliveryPath(args.path);
      const obj = await ctx.bucket.get(objectKey(tag, versionRow.v, path));
      if (!obj) throw toolError(`no such file ${path} in ${tag} v${versionRow.v}`, 404);
      if (obj.bytes.byteLength > 512 * 1024) {
        throw toolError(`file ${path} exceeds the 512 KiB MCP read cap; fetch the bundle instead`, 400);
      }
      return text(new TextDecoder().decode(obj.bytes));
    }
    default:
      throw toolError(`unknown tool ${name}`);
  }
}

function bundleUrl(req: Request, ctx: AppContext, tag: string, v: number): string {
  const base = ctx.env.DELIVERY_BASE_URL ?? new URL(req.url).origin;
  return `${base}/s/${tag}/v:${v}/skill.tgz`;
}

function rpcOk(id: unknown, result: unknown): Response {
  return json({ jsonrpc: "2.0", id, result });
}

function rpcError(id: unknown, code: number, message: string): Response {
  return json({ jsonrpc: "2.0", id, error: { code, message } });
}

function text(s: string): { content: Array<{ type: string; text: string }> } {
  return { content: [{ type: "text", text: s }] };
}

function toolError(message: string, status = 400): Error & { status: number } {
  return Object.assign(new Error(message), { status, code: "tool-error" });
}
