// Skill delivery: versioned immutable objects plus a D1-resolved latest.
//   GET /s/:tag/latest/<path> -> current version file, max-age=60
//   GET /s/:tag/v:N/<path>    -> immutable versioned file, max-age=1y
// latest is resolved from D1 on every request, never stored as duplicate
// objects. Private skills need a bearer token with a grant.

import { apiError, apiErrorObj } from "../lib/http.ts";
import { canReadTag } from "../lib/auth.ts";
import { normalizeDeliveryPath, normalizeTag } from "../lib/validate.ts";
import { objectKey } from "../store/store.ts";
import type { AppContext, Route } from "./ctx.ts";

export const deliveryRoutes: Route[] = [{ method: "GET", pattern: /^\/s\/(.+)$/, handler: deliver }];

async function deliver(req: Request, ctx: AppContext, match: RegExpMatchArray): Promise<Response> {
  const rest = decodeURIComponent(match[1]);
  // Split "<tag>/latest/<path>" or "<tag>/v:N/<path>". The tag itself
  // contains a slash, so scan for the version segment explicitly.
  const segments = rest.split("/").filter((s) => s.length > 0);
  const at = segments.findIndex((s) => s === "latest" || /^v:\d+$/.test(s));
  if (at < 1 || at === segments.length - 1) {
    throw apiErrorObj("bad-path", "want /s/<tag>/latest/<path> or /s/<tag>/v:N/<path>", 400);
  }
  const tag = normalizeTag(segments.slice(0, at).join("/"));
  const versionSeg = segments[at];
  const path = normalizeDeliveryPath(segments.slice(at + 1).join("/"));

  let version: number;
  let immutable: boolean;
  if (versionSeg === "latest") {
    const latest = await ctx.store.latestVersion(tag);
    if (!latest) {
      const skill = await ctx.store.getSkill(tag);
      if (!skill) return apiError("skill-not-found", `unknown skill tag ${tag}`, 404);
      if (!(await canReadTag(ctx.auth, ctx.store, tag, skill.visibility))) {
        return apiError("forbidden", "private skill: bearer token with a grant required", 403);
      }
      return apiError("no-versions", `skill ${tag} has no published versions yet`, 404);
    }
    version = latest.v;
    immutable = false;
  } else {
    version = parseInt(versionSeg.slice(2), 10);
    immutable = true;
  }

  const skill = await ctx.store.getSkill(tag);
  if (!skill) return apiError("skill-not-found", `unknown skill tag ${tag}`, 404);
  if (!(await canReadTag(ctx.auth, ctx.store, tag, skill.visibility))) {
    return apiError("forbidden", "private skill: bearer token with a grant required", 403);
  }

  const obj = await ctx.bucket.get(objectKey(tag, version, path));
  if (!obj) return apiError("file-not-found", `no such file ${path} in ${tag} v${version}`, 404);

  const headers: Record<string, string> = {
    "content-type": obj.contentType,
    "cache-control": immutable ? "public, max-age=31536000, immutable" : "public, max-age=60",
    "x-skillgen-tag": tag,
    "x-skillgen-version": String(version),
  };
  const bytes = obj.bytes as Uint8Array<ArrayBuffer>;
  return new Response(bytes, { status: 200, headers });
}
