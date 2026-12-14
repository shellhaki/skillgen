// Shared test harness: app over in-memory adapters plus helpers that drive
// the full job -> claim -> complete publish flow like the runner does.

import { createHash } from "node:crypto";
import { createApp } from "../src/app.ts";
import { MemoryBucket, MemoryStore } from "../src/store/memory.ts";

export const ADMIN = "test-admin-token";
export const RUNNER = "test-runner-token";
export const WEBHOOK_SECRET = "test-webhook-secret";

export function makeApp() {
  const store = new MemoryStore();
  const bucket = new MemoryBucket();
  const enqueued: string[] = [];
  const app = createApp({
    store,
    bucket,
    env: {
      REGISTRY_ADMIN_TOKEN: ADMIN,
      RUNNER_TOKEN: RUNNER,
      GITHUB_WEBHOOK_SECRET: WEBHOOK_SECRET,
      DELIVERY_BASE_URL: "https://cdn.skillgen.dev",
    },
    enqueueWebhook: async (jobId: string) => void enqueued.push(jobId),
  });
  return { app, store, bucket, enqueued };
}

export function sha256HexText(s: string): string {
  return createHash("sha256").update(s, "utf-8").digest("hex");
}

export function req(
  method: string,
  path: string,
  opts: { body?: unknown; token?: string; headers?: Record<string, string> } = {},
): Request {
  const headers = new Headers({ ...(opts.headers ?? {}) });
  if (opts.body !== undefined && !headers.has("content-type")) headers.set("content-type", "application/json");
  if (opts.token) headers.set("authorization", `Bearer ${opts.token}`);
  return new Request(`https://registry.test${path}`, {
    method,
    headers,
    body: opts.body === undefined ? undefined : typeof opts.body === "string" ? opts.body : JSON.stringify(opts.body),
  });
}

export async function json(res: Response): Promise<{ status: number; body: Record<string, unknown>; headers: Headers }> {
  const text = await res.text();
  return { status: res.status, body: text ? (JSON.parse(text) as Record<string, unknown>) : {}, headers: res.headers };
}

/** Publish one skill version through the real endpoints. Returns {tag, version}. */
export async function publishSkill(
  app: { fetch: (r: Request) => Promise<Response> },
  opts: { tag?: string; skill?: string; repo?: string; baseVersion?: number } = {},
): Promise<{ tag: string; version: number; jobId: string }> {
  const tag = opts.tag ?? "acme/demo";
  const source: Record<string, unknown> = { type: "github-public", repo: opts.repo ?? "acme/demo", ref: "abc123" };
  if (opts.baseVersion !== undefined) source.base_version = opts.baseVersion;
  const created = await json(await app.fetch(req("POST", "/v1/jobs", { body: { source, tag }, token: ADMIN })));
  if (created.status !== 201) throw new Error(`setup: job create failed: ${JSON.stringify(created.body)}`);
  const jobId = created.body.job_id as string;
  const claimed = await json(await app.fetch(req("GET", "/v1/jobs/next", { token: RUNNER })));
  if (claimed.status !== 200) throw new Error("setup: claim failed");

  // Runner learns the next version from skill metadata (may be 404 on first publish).
  const meta = await json(await app.fetch(req("GET", `/v1/skills/${tag}`)));
  const latest = meta.status === 200 ? Math.max(0, ...((meta.body.versions as Array<{ version: number }>).map((v) => v.version))) : 0;
  const version = latest + 1;

  const skillMd = `# ${opts.skill ?? "demo"}\n\nv${version} content.\n`;
  const tgz = `fake-tgz-bytes-v${version}`;
  const manifestObj = {
    skill: opts.skill ?? "demo",
    tag,
    version,
    source_repo: opts.repo ?? "acme/demo",
    source_commit: "abc123",
    generated_at: new Date().toISOString(),
    generator: { model: "test", runner: "test/0" },
    entry: "SKILL.md",
    bundle: "skill.tgz",
    files: [
      { path: "SKILL.md", size: Buffer.byteLength(skillMd), sha256: sha256HexText(skillMd) },
      { path: "skill.tgz", size: Buffer.byteLength(tgz), sha256: sha256HexText(tgz) },
      { path: "manifest.json", size: 0, sha256: "0".repeat(64) }, // listing entry (self-hash exception)
    ],
  };
  const manifestJson = JSON.stringify(manifestObj, null, 2) + "\n";
  const done = await json(
    await app.fetch(
      req("POST", `/v1/jobs/${jobId}/complete`, {
        token: RUNNER,
        body: {
          manifest: manifestObj,
          files: [
            { path: "SKILL.md", content: skillMd },
            { path: "skill.tgz", content: tgz },
            { path: "manifest.json", content: manifestJson },
          ],
        },
      }),
    ),
  );
  if (done.status !== 200) throw new Error(`setup: complete failed: ${JSON.stringify(done.body)}`);
  return { tag, version, jobId };
}
