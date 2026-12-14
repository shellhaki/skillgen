// Local dev server: the same app over node:sqlite + filesystem storage.
//   npm run dev  (or: node src/local/dev.ts)
// Serves on REGISTRY_DEV_PORT (default 18714) with a seeded demo skill so
// the dashboard, CLI, and MCP inspector have something to read immediately.
// State lives in .dev/ (gitignored via dist-style scratch; delete to reset).

import { createServer } from "node:http";
import { createHash } from "node:crypto";
import { existsSync, mkdirSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { createApp } from "../app.ts";
import { SqliteStore } from "./sqlite.ts";
import { FsBucket } from "./fsbucket.ts";
import { objectKey } from "../store/store.ts";

const ROOT = join(dirname(fileURLToPath(import.meta.url)), "..", "..");
const PORT = parseInt(process.env.REGISTRY_DEV_PORT ?? "18714", 10);

const devDir = join(ROOT, ".dev");
mkdirSync(devDir, { recursive: true });

const store = new SqliteStore(join(devDir, "registry.db"));
const bucket = new FsBucket(join(devDir, "objects"));

await seedDemo(store, bucket, PORT);

const app = createApp({
  store,
  bucket,
  env: {
    REGISTRY_ADMIN_TOKEN: process.env.REGISTRY_ADMIN_TOKEN ?? "dev-admin-token",
    RUNNER_TOKEN: process.env.RUNNER_TOKEN ?? "dev-runner-token",
    GITHUB_WEBHOOK_SECRET: process.env.GITHUB_WEBHOOK_SECRET ?? "dev-webhook-secret",
    DELIVERY_BASE_URL: process.env.DELIVERY_BASE_URL ?? `http://127.0.0.1:${PORT}`,
  },
});

createServer((nodeReq, nodeRes) => {
  const chunks: Buffer[] = [];
  nodeReq.on("data", (c) => chunks.push(c as Buffer));
  nodeReq.on("end", () => {
    void (async () => {
      try {
        const url = `http://127.0.0.1:${PORT}${nodeReq.url ?? "/"}`;
        const headers = new Headers();
        for (const [k, v] of Object.entries(nodeReq.headers)) {
          if (Array.isArray(v)) v.forEach((x) => headers.append(k, x));
          else if (v !== undefined) headers.set(k, v);
        }
        const req = new Request(url, {
          method: nodeReq.method ?? "GET",
          headers,
          body: chunks.length > 0 ? Buffer.concat(chunks) : undefined,
        });
        const res = await app.fetch(req);
        const outHeaders: Record<string, string> = {};
        res.headers.forEach((value, key) => {
          outHeaders[key] = value;
        });
        nodeRes.writeHead(res.status, outHeaders);
        nodeRes.end(Buffer.from(await res.arrayBuffer()));
      } catch (err) {
        console.error(err);
        nodeRes.writeHead(500, { "content-type": "application/json" });
        nodeRes.end(JSON.stringify({ error: { code: "internal", message: "internal error" } }));
      }
    })();
  });
}).listen(PORT, "127.0.0.1", () => {
  console.log(`skillgen registry dev server on http://127.0.0.1:${PORT} (state in .dev/)`);
});

async function seedDemo(store: SqliteStore, bucket: FsBucket, port: number): Promise<void> {
  if (await store.getSkill("demo/hello")) return; // already seeded
  const now = new Date().toISOString();
  await store.reserveSkill("demo/hello", "dev", "public", "demo/hello");
  const skillMd = `# hello\n\nDemo skill served by the registry dev server.\n\nSee \`manifest.json\` for version metadata.\n`;
  const skillBytes = new TextEncoder().encode(skillMd);
  // Build a self-consistent manifest the same way the runner does: hash the
  // final manifest bytes, then embed that entry.
  const draft = {
    skill: "hello",
    tag: "demo/hello",
    version: 1,
    source_repo: "demo/hello",
    source_commit: "seed00000000000000000000000000000000000000",
    generated_at: now,
    generator: { model: "dev-seed", runner: "skillgen-registry/0.1.0" },
    entry: "SKILL.md",
    bundle: "skill.tgz",
    files: [
      { path: "SKILL.md", size: skillBytes.byteLength, sha256: sha256Hex(skillBytes) },
      { path: "skill.tgz", size: 0, sha256: "0".repeat(64) },
      { path: "manifest.json", size: 0, sha256: "" },
    ],
  };
  const withPlaceholder = JSON.stringify({ ...draft }, null, 2) + "\n";
  const manifestBytes = new TextEncoder().encode(withPlaceholder);
  // Self-hash exception: the manifest.json entry is a listing entry, not a
  // verifiable one (see README), so the seed records the placeholder hash.
  draft.files[2] = { path: "manifest.json", size: manifestBytes.byteLength, sha256: sha256Hex(manifestBytes) };
  const finalBytes = new TextEncoder().encode(JSON.stringify(draft, null, 2) + "\n");
  await bucket.put(objectKey("demo/hello", 1, "SKILL.md"), skillBytes, "text/markdown; charset=utf-8");
  await bucket.put(objectKey("demo/hello", 1, "manifest.json"), finalBytes, "application/json; charset=utf-8");
  await store.insertVersion({
    tag: "demo/hello",
    v: 1,
    commit: "seed00000000000000000000000000000000000000",
    created_at: now,
    job_id: null,
    manifest_json: new TextDecoder().decode(finalBytes),
  });
  // Seed an expired-lease job so runner polling demos have something to claim.
  await store.createJob({
    id: "job_demoseed0000000001",
    tag: "demo/hello",
    status: "queued",
    source_json: JSON.stringify({ type: "github-public", repo: "demo/hello", ref: "seed" }),
    lease_until: null,
    error: null,
    created_at: now,
    updated_at: now,
  });
  if (!existsSync(join(devDir, "README"))) {
    const { writeFileSync } = await import("node:fs");
    writeFileSync(
      join(devDir, "README"),
      `Local dev state for the registry (port ${port}). Delete this directory to reset.\n` +
        `DO NOT COMMIT: dev tokens live in the database, not in git.\n`,
    );
  }
}

function sha256Hex(bytes: Uint8Array): string {
  return createHash("sha256").update(bytes).digest("hex");
}
