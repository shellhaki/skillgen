import { describe, it } from "node:test";
import assert from "node:assert/strict";
import { createHmac } from "node:crypto";
import { WEBHOOK_SECRET, json, makeApp, req } from "./helpers.ts";

function signedPush(payload: unknown, secret = WEBHOOK_SECRET): Request {
  const raw = JSON.stringify(payload);
  const sig = "sha256=" + createHmac("sha256", secret).update(raw, "utf-8").digest("hex");
  return req("POST", "/v1/github/webhook", {
    body: raw,
    headers: { "x-hub-signature-256": sig, "x-github-event": "push" },
  });
}

describe("github webhook", () => {
  it("enqueues one diff job per linked skill", async () => {
    const { app, store, enqueued } = makeApp();
    await store.reserveSkill("acme/web", "u1", "public", "acme/web");
    await store.reserveSkill("acme/other", "u1", "public", "acme/other");
    const res = await json(
      await app.fetch(
        signedPush({
          ref: "refs/heads/main",
          after: "deadbeef",
          repository: { full_name: "acme/web" },
          commits: [{ added: ["a.md"], removed: [], modified: ["b.md"] }],
        }),
      ),
    );
    assert.equal(res.status, 200);
    assert.equal((res.body.enqueued as unknown[]).length, 1);
    assert.equal(enqueued.length, 1);
    const jobs = await store.listJobs("acme/web", "queued");
    assert.equal(jobs.length, 1);
    const source = JSON.parse(jobs[0].source_json) as { changed_files: string[]; ref: string };
    assert.deepEqual(source.changed_files.sort(), ["a.md", "b.md"]);
    assert.equal(source.ref, "deadbeef");
  });

  it("rejects bad signatures and ignores non-push events", async () => {
    const { app } = makeApp();
    const raw = JSON.stringify({ repository: { full_name: "a/b" }, after: "x" });
    const bad = await json(
      await app.fetch(req("POST", "/v1/github/webhook", { body: raw, headers: { "x-hub-signature-256": "sha256=" + "0".repeat(64) } })),
    );
    assert.equal(bad.status, 401);
    const sig = "sha256=" + createHmac("sha256", WEBHOOK_SECRET).update(raw, "utf-8").digest("hex");
    const ignored = await json(
      await app.fetch(
        req("POST", "/v1/github/webhook", { body: raw, headers: { "x-hub-signature-256": sig, "x-github-event": "ping" } }),
      ),
    );
    assert.equal(ignored.status, 200);
    assert.equal(ignored.body.ignored, "ping");
  });
});
