// Skill metadata endpoints. Tags contain a slash (<owner>/<repo>), so these
// routes match the remainder of the path as the tag.

import { apiError, decodeCursor, json, page } from "../lib/http.ts";
import { canReadTag, requireWriter } from "../lib/auth.ts";
import { normalizeTag } from "../lib/validate.ts";
import type { AppContext, Route } from "./ctx.ts";

const PAGE_LIMIT = 50;

export const skillRoutes: Route[] = [
  { method: "GET", pattern: /^\/v1\/skills$/, handler: listSkills },
  { method: "POST", pattern: /^\/v1\/skills\/(.+)\/reserve$/, handler: reserveSkill },
  { method: "GET", pattern: /^\/v1\/skills\/(.+)$/, handler: getSkill },
];

async function listSkills(req: Request, ctx: AppContext): Promise<Response> {
  const url = new URL(req.url);
  const q = url.searchParams.get("q") ?? "";
  const offset = decodeCursor(url.searchParams.get("cursor"));
  const skills = await ctx.store.listSkills(q);
  const items = [];
  for (const skill of skills) {
    // The public list shows public tags only; private tags stay invisible
    // without a grant even in listings.
    if (!(await canReadTag(ctx.auth, ctx.store, skill.tag, skill.visibility))) continue;
    const latest = await ctx.store.latestVersion(skill.tag);
    items.push({
      tag: skill.tag,
      visibility: skill.visibility,
      latest_version: latest?.v ?? null,
      updated_at: latest?.created_at ?? skill.created_at,
    });
  }
  return json(page(items, offset, PAGE_LIMIT));
}

async function getSkill(_req: Request, ctx: AppContext, match: RegExpMatchArray): Promise<Response> {
  const tag = normalizeTag(decodeURIComponent(match[1]));
  const skill = await ctx.store.getSkill(tag);
  if (!skill) return apiError("skill-not-found", `unknown skill tag ${tag}`, 404);
  if (!(await canReadTag(ctx.auth, ctx.store, tag, skill.visibility))) {
    return apiError("forbidden", "private skill: bearer token with a grant required", 403);
  }
  const versions = await ctx.store.listVersions(tag);
  return json({
    tag: skill.tag,
    visibility: skill.visibility,
    repo: skill.repo,
    created_at: skill.created_at,
    versions: versions.map((v) => ({
      version: v.v,
      commit: v.commit,
      created_at: v.created_at,
      job_id: v.job_id,
    })),
  });
}

async function reserveSkill(_req: Request, ctx: AppContext, match: RegExpMatchArray): Promise<Response> {
  requireWriter(ctx.auth);
  const tag = normalizeTag(decodeURIComponent(match[1]));
  const owner = ctx.auth.userId ?? ctx.auth.scope;
  const ok = await ctx.store.reserveSkill(tag, owner, "public", null);
  if (!ok) return apiError("tag-taken", `skill tag ${tag} is already reserved`, 409);
  return json({ ok: true, tag }, 201);
}
