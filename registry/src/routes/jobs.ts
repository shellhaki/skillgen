// Job endpoints: submit, poll, claim, heartbeat, complete, fail, list.
// Lifecycle: queued -> claimed -> provisioning -> scanning -> generating ->
// publishing -> done, with failed reachable from any state. The runner holds
// a lease via heartbeat; an expired lease returns the job to queued.

import { apiError, apiErrorObj, decodeCursor, json, page, readJson } from "../lib/http.ts";
import { requireRunner, requireWriter } from "../lib/auth.ts";
import { normalizeTag, parseJobSource, parsePublishManifest } from "../lib/validate.ts";
import type { PublishManifest } from "../lib/validate.ts";
import { objectKey } from "../store/store.ts";
import type { JobRow, JobSource, JobStatus } from "../types.ts";
import type { AppContext, Route } from "./ctx.ts";

export const LEASE_MS = 60_000;
const PAGE_LIMIT = 50;

export const jobRoutes: Route[] = [
  { method: "POST", pattern: /^\/v1\/jobs$/, handler: createJob },
  { method: "GET", pattern: /^\/v1\/jobs$/, handler: listJobs },
  { method: "GET", pattern: /^\/v1\/jobs\/next$/, handler: claimNext },
  { method: "GET", pattern: /^\/v1\/jobs\/([^/]+)$/, handler: getJob },
  { method: "POST", pattern: /^\/v1\/jobs\/([^/]+)\/heartbeat$/, handler: heartbeat },
  { method: "POST", pattern: /^\/v1\/jobs\/([^/]+)\/complete$/, handler: completeJob },
  { method: "POST", pattern: /^\/v1\/jobs\/([^/]+)\/fail$/, handler: failJob },
];

async function createJob(req: Request, ctx: AppContext): Promise<Response> {
  requireWriter(ctx.auth);
  const body = (await readJson(req)) as { source?: unknown; tag?: unknown; base_version?: unknown };
  const source = parseJobSource(body.source);
  if (body.base_version !== undefined) {
    if (typeof body.base_version !== "number" || !Number.isInteger(body.base_version) || body.base_version < 1) {
      throw apiErrorObj("bad-source", "base_version must be a positive integer", 400);
    }
    source.base_version = body.base_version;
  }
  let tag: string | null = null;
  if (body.tag !== undefined) {
    if (typeof body.tag !== "string") throw apiErrorObj("bad-tag", "tag must be a string", 400);
    tag = normalizeTag(body.tag);
  }
  const id = `job_${crypto.randomUUID().replace(/-/g, "").slice(0, 20)}`;
  const nowIso = ctx.now().toISOString();
  await ctx.store.createJob({
    id,
    tag,
    status: "queued",
    source_json: JSON.stringify(source),
    lease_until: null,
    error: null,
    created_at: nowIso,
    updated_at: nowIso,
  });
  return json({ job_id: id }, 201);
}

async function listJobs(req: Request, ctx: AppContext): Promise<Response> {
  const url = new URL(req.url);
  const tagParam = url.searchParams.get("tag");
  const statusParam = url.searchParams.get("status");
  const tag = tagParam ? normalizeTag(tagParam) : null;
  if (statusParam && !isStatus(statusParam)) throw apiErrorObj("bad-status", "unknown job status", 400);
  const offset = decodeCursor(url.searchParams.get("cursor"));
  const jobs = await ctx.store.listJobs(tag, statusParam);
  const items = await Promise.all(jobs.map((j) => jobView(ctx, j)));
  return json(page(items, offset, PAGE_LIMIT));
}

async function getJob(_req: Request, ctx: AppContext, match: RegExpMatchArray): Promise<Response> {
  const job = await ctx.store.getJob(match[1]);
  if (!job) return apiError("job-not-found", "unknown job id", 404);
  return json(await jobView(ctx, job));
}

async function claimNext(_req: Request, ctx: AppContext): Promise<Response> {
  requireRunner(ctx.auth);
  const now = ctx.now();
  const leaseUntil = new Date(now.getTime() + LEASE_MS).toISOString();
  const job = await ctx.store.claimNext(now.toISOString(), leaseUntil);
  if (!job) return new Response(null, { status: 204 });
  // The runner needs the full source to do the work, so the claim response
  // carries it. List/get views stay lean (jobView): they never leak upload
  // blobs or job inputs to dashboard readers.
  const source = parseSourceLenient(job.source_json);
  return json({
    ...(await jobView(ctx, job)),
    source,
    base_version: source.base_version ?? null,
    changed_files: source.changed_files ?? [],
  });
}

async function heartbeat(_req: Request, ctx: AppContext, match: RegExpMatchArray): Promise<Response> {
  requireRunner(ctx.auth);
  const leaseUntil = new Date(ctx.now().getTime() + LEASE_MS).toISOString();
  const ok = await ctx.store.heartbeat(match[1], leaseUntil);
  if (!ok) return apiError("job-not-found", "unknown job id or job is terminal", 404);
  // Runner moves through provisioning..publishing implicitly; surface the
  // heartbeat as the lease renewal it is.
  return json({ ok: true, lease_until: leaseUntil });
}

async function failJob(req: Request, ctx: AppContext, match: RegExpMatchArray): Promise<Response> {
  requireRunner(ctx.auth);
  const body = (await readJson(req)) as { error?: unknown };
  const error = typeof body.error === "string" && body.error ? body.error.slice(0, 2000) : "job failed";
  const ok = await ctx.store.setJobStatus(match[1], "failed", error);
  if (!ok) return apiError("job-not-found", "unknown job id", 404);
  return json({ ok: true });
}

interface CompleteFile {
  path: string;
  content_b64?: string;
  content?: string;
  content_type?: string;
}

async function completeJob(req: Request, ctx: AppContext, match: RegExpMatchArray): Promise<Response> {
  requireRunner(ctx.auth);
  const job = await ctx.store.getJob(match[1]);
  if (!job) return apiError("job-not-found", "unknown job id", 404);
  if (job.status === "done" || job.status === "failed") {
    return apiError("job-terminal", `job is already ${job.status}`, 409);
  }
  const body = (await readJson(req, 16 * 1024 * 1024)) as { manifest?: unknown; files?: unknown };
  const manifest = parsePublishManifest(body.manifest);
  const tag = normalizeTag(job.tag ?? manifest.tag);
  if (job.tag && normalizeTag(manifest.tag) !== tag) {
    return apiError("tag-mismatch", "manifest tag does not match job tag", 400);
  }
  if (!Array.isArray(body.files) || body.files.length === 0) {
    throw apiErrorObj("bad-files", "files[] is required on complete", 400);
  }
  const files = body.files as CompleteFile[];
  const source = parseSourceLenient(job.source_json);

  // First publish reserves the tag. A publish to a taken tag is an update
  // only when the job targeted that tag or carries a base_version;
  // otherwise it collides with 409 tag-taken.
  const existing = await ctx.store.getSkill(tag);
  if (!existing) {
    const owner = ctx.auth.userId ?? "runner";
    await ctx.store.reserveSkill(tag, owner, "public", repoOf(job));
  } else if (!job.tag && source.base_version === undefined) {
    return apiError("tag-taken", `skill tag ${tag} is already reserved`, 409);
  }

  // The registry assigns version = latest + 1. The runner learns latest from
  // GET /v1/skills/:tag, embeds the next version in its manifest, and retries
  // on 409. Requiring the version up front keeps the stored manifest.json
  // byte-identical to what the runner hashed (no registry rewrite can keep
  // the manifest's self-hash valid).
  const latest = await ctx.store.latestVersion(tag);
  const version = (latest?.v ?? 0) + 1;
  if (manifest.version !== version) {
    return apiError("version-mismatch", `next version for ${tag} is ${version}`, 409);
  }

  // Verify every uploaded file against the manifest hashes before writing.
  const manifestByPath = new Map(manifest.files.map((f) => [f.path, f]));
  if (!manifestByPath.has("manifest.json")) {
    throw apiErrorObj("bad-manifest", "manifest.files[] must include manifest.json itself", 400);
  }
  if (!manifestByPath.has(manifest.entry)) {
    throw apiErrorObj("bad-manifest", `manifest.entry ${manifest.entry} is not in files[]`, 400);
  }
  const nowIso = ctx.now().toISOString();
  let storedManifestJson: string | null = null;
  for (const file of files) {
    if (typeof file.path !== "string" || file.path.includes("..")) {
      throw apiErrorObj("bad-files", `invalid file path ${JSON.stringify(file.path)}`, 400);
    }
    const bytes = decodeFile(file);
    const expected = manifestByPath.get(file.path);
    if (!expected) throw apiErrorObj("bad-files", `file ${file.path} is not in the manifest`, 400);
    const bundlePath = manifest.bundle ?? "skill.tgz";
    if (file.path === "manifest.json" || file.path === bundlePath) {
      // Self-hash and bundle-hash exceptions (documented in README): a
      // manifest cannot embed the hash of its own final bytes, and no
      // in-manifest hash can equal the hash of the bundle embedding it
      // (computing it is a hash preimage), so both entries are listing
      // entries, not verifiable ones. The bytes must still be present and
      // non-empty; every other file is hash- and size-verified.
      if (bytes.byteLength === 0) {
        throw apiErrorObj("bad-files", `file ${file.path} is empty`, 400);
      }
    } else {
      const actualHash = await sha256HexBytes(bytes);
      if (actualHash !== expected.sha256.toLowerCase()) {
        throw apiErrorObj("hash-mismatch", `sha256 mismatch for ${file.path}`, 400);
      }
      if (bytes.byteLength !== expected.size) {
        throw apiErrorObj("size-mismatch", `size mismatch for ${file.path}`, 400);
      }
    }
    if (file.path === "manifest.json") {
      const uploaded = JSON.parse(new TextDecoder().decode(bytes)) as PublishManifest;
      if (uploaded.version !== version || normalizeTag(uploaded.tag) !== tag) {
        throw apiErrorObj("bad-manifest", "uploaded manifest.json disagrees with the submitted manifest", 400);
      }
      storedManifestJson = new TextDecoder().decode(bytes);
    }
    await ctx.bucket.put(objectKey(tag, version, file.path), bytes, guessContentType(file));
  }
  if (!storedManifestJson) {
    throw apiErrorObj("bad-files", "files[] must include the manifest.json bytes", 400);
  }

  await ctx.store.insertVersion({
    tag,
    v: version,
    commit: manifest.source_commit ?? null,
    created_at: nowIso,
    job_id: job.id,
    manifest_json: storedManifestJson,
  });
  await ctx.store.finishJob(job.id, tag);
  return json({ ok: true, tag, version });
}

async function jobView(ctx: AppContext, job: JobRow): Promise<Record<string, unknown>> {
  const view: Record<string, unknown> = {
    job_id: job.id,
    status: job.status,
    tag: job.tag,
    error: job.error,
  };
  if (job.status === "done" && job.tag) {
    const latest = await ctx.store.latestVersion(job.tag);
    if (latest) {
      view.version = latest.v;
      view.manifest = JSON.parse(latest.manifest_json);
    }
  }
  return view;
}

function parseSourceLenient(sourceJson: string): JobSource {
  try {
    return JSON.parse(sourceJson) as JobSource;
  } catch {
    return { type: "upload", files: [] };
  }
}

function repoOf(job: JobRow): string | null {
  try {
    const source = JSON.parse(job.source_json) as { repo?: unknown };
    return typeof source.repo === "string" ? source.repo : null;
  } catch {
    return null;
  }
}

function isStatus(s: string): s is JobStatus {
  return ["queued", "claimed", "provisioning", "scanning", "generating", "publishing", "done", "failed"].includes(s);
}

function decodeFile(file: CompleteFile): Uint8Array {
  if (typeof file.content_b64 === "string") {
    const bin = atob(file.content_b64);
    const bytes = new Uint8Array(bin.length);
    for (let i = 0; i < bin.length; i++) bytes[i] = bin.charCodeAt(i);
    return bytes;
  }
  if (typeof file.content === "string") return new TextEncoder().encode(file.content);
  throw apiErrorObj("bad-files", `file ${file.path} needs content_b64 or content`, 400);
}

async function sha256HexBytes(bytes: Uint8Array): Promise<string> {
  const digest = await crypto.subtle.digest("SHA-256", bytes as BufferSource);
  return [...new Uint8Array(digest)].map((b) => b.toString(16).padStart(2, "0")).join("");
}

function guessContentType(file: CompleteFile): string {
  if (file.content_type) return file.content_type;
  if (file.path.endsWith(".md")) return "text/markdown; charset=utf-8";
  if (file.path.endsWith(".json")) return "application/json; charset=utf-8";
  if (file.path.endsWith(".tgz") || file.path.endsWith(".tar.gz")) return "application/gzip";
  if (file.path.endsWith(".html")) return "text/html; charset=utf-8";
  return "application/octet-stream";
}
