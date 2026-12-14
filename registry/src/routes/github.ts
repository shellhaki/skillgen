// GitHub push webhook: verifies HMAC with GITHUB_WEBHOOK_SECRET, accepts push
// events only, and enqueues one diff job per linked skill. In production the
// job ids are also sent to the Queue for the runner autoscaler; the runner
// itself polls GET /v1/jobs/next, so the queue is advisory.

import { apiError, apiErrorObj, json } from "../lib/http.ts";
import type { AppContext, Route } from "./ctx.ts";

export const githubRoutes: Route[] = [{ method: "POST", pattern: /^\/v1\/github\/webhook$/, handler: webhook }];

interface PushEvent {
  ref?: unknown;
  after?: unknown;
  repository?: { full_name?: unknown };
  commits?: Array<{ added?: string[]; removed?: string[]; modified?: string[] }>;
}

async function webhook(req: Request, ctx: AppContext): Promise<Response> {
  const secret = ctx.env.GITHUB_WEBHOOK_SECRET;
  if (!secret) return apiError("webhook-unconfigured", "github webhook secret is not set", 503);
  const raw = await req.text();
  const signature = req.headers.get("x-hub-signature-256") ?? "";
  if (!(await signatureValid(raw, signature, secret))) {
    throw apiErrorObj("bad-signature", "invalid webhook signature", 401);
  }
  const event = req.headers.get("x-github-event") ?? "";
  if (event !== "push") return json({ ok: true, ignored: event }); // push events only
  let payload: PushEvent;
  try {
    payload = JSON.parse(raw) as PushEvent;
  } catch {
    throw apiErrorObj("bad-json", "webhook body is not valid JSON", 400);
  }
  const repo = typeof payload.repository?.full_name === "string" ? payload.repository.full_name.toLowerCase() : null;
  const commit = typeof payload.after === "string" ? payload.after : null;
  if (!repo || !commit) throw apiErrorObj("bad-webhook", "push event needs repository.full_name and after", 400);

  const skills = await ctx.store.skillsByRepo(repo);
  const changed = new Set<string>();
  for (const c of payload.commits ?? []) {
    for (const f of [...(c.added ?? []), ...(c.removed ?? []), ...(c.modified ?? [])]) changed.add(f);
  }
  const nowIso = ctx.now().toISOString();
  const enqueued: string[] = [];
  for (const skill of skills) {
    const latest = await ctx.store.latestVersion(skill.tag);
    const id = `job_${crypto.randomUUID().replace(/-/g, "").slice(0, 20)}`;
    await ctx.store.createJob({
      id,
      tag: skill.tag,
      status: "queued",
      source_json: JSON.stringify({
        type: "github-public",
        repo,
        ref: commit,
        base_version: latest?.v,
        changed_files: [...changed],
      }),
      lease_until: null,
      error: null,
      created_at: nowIso,
      updated_at: nowIso,
    });
    await ctx.enqueueWebhook(id);
    enqueued.push(id);
  }
  return json({ ok: true, enqueued });
}

async function signatureValid(raw: string, signature: string, secret: string): Promise<boolean> {
  const match = /^sha256=([0-9a-f]{64})$/.exec(signature);
  if (!match) return false;
  const key = await crypto.subtle.importKey("raw", new TextEncoder().encode(secret), { name: "HMAC", hash: "SHA-256" }, false, [
    "sign",
  ]);
  const mac = await crypto.subtle.sign("HMAC", key, new TextEncoder().encode(raw));
  const hex = [...new Uint8Array(mac)].map((b) => b.toString(16).padStart(2, "0")).join("");
  return timingSafeEqualHex(hex, match[1]);
}

function timingSafeEqualHex(a: string, b: string): boolean {
  if (a.length !== b.length) return false;
  let diff = 0;
  for (let i = 0; i < a.length; i++) diff |= a.charCodeAt(i) ^ b.charCodeAt(i);
  return diff === 0;
}
