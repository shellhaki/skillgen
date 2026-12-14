import { describe, it } from "node:test";
import assert from "node:assert/strict";
import { mkdtempSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { SqliteStore } from "../src/local/sqlite.ts";
import { FsBucket } from "../src/local/fsbucket.ts";
import { createApp } from "../src/app.ts";
import { json, req } from "./helpers.ts";

describe("local adapters (sqlite + fs)", () => {
  it("round-trips the full app over sqlite and the filesystem", async () => {
    const dir = mkdtempSync(join(tmpdir(), "skillgen-reg-"));
    const store = new SqliteStore(join(dir, "registry.db"));
    const bucket = new FsBucket(join(dir, "objects"));
    const app = createApp({ store, bucket, env: { RUNNER_TOKEN: "r", REGISTRY_ADMIN_TOKEN: "a" } });

    const health = await json(await app.fetch(req("GET", "/health")));
    assert.equal(health.status, 200);

    // Reserve + version + delivery through the real routes.
    const reserve = await json(await app.fetch(req("POST", "/v1/skills/demo/fs/reserve", { token: "a" })));
    assert.equal(reserve.status, 201);
    await store.insertVersion({
      tag: "demo/fs",
      v: 1,
      commit: null,
      created_at: new Date().toISOString(),
      job_id: null,
      manifest_json: JSON.stringify({ tag: "demo/fs", version: 1 }),
    });
    await bucket.put("skills/demo/fs/v1/SKILL.md", new TextEncoder().encode("# fs\n"), "text/markdown");
    const file = await app.fetch(req("GET", "/s/demo/fs/latest/SKILL.md"));
    assert.equal(file.status, 200);
    assert.match(await file.text(), /# fs/);

    // Atomic claim works on sqlite too.
    const now = new Date().toISOString();
    await store.createJob({
      id: "job_sqlite1",
      tag: null,
      status: "queued",
      source_json: "{}",
      lease_until: null,
      error: null,
      created_at: now,
      updated_at: now,
    });
    const claimed = await store.claimNext(now, new Date(Date.now() + 60000).toISOString());
    assert.equal(claimed?.id, "job_sqlite1");
    const none = await store.claimNext(now, new Date(Date.now() + 60000).toISOString());
    assert.equal(none, null);
    store.close();
  });
});
