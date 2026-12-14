import { describe, it } from "node:test";
import assert from "node:assert/strict";
import { ADMIN, RUNNER, json, makeApp, req } from "./helpers.ts";

describe("jobs", () => {
  it("creates a job and returns its id", async () => {
    const { app } = makeApp();
    const res = await json(
      await app.fetch(req("POST", "/v1/jobs", { token: ADMIN, body: { source: { type: "github-public", repo: "a/b", ref: "x" } } })),
    );
    assert.equal(res.status, 201);
    assert.match(res.body.job_id as string, /^job_/);
  });

  it("rejects writes without a token", async () => {
    const { app } = makeApp();
    const res = await json(await app.fetch(req("POST", "/v1/jobs", { body: { source: { type: "github-public", repo: "a/b" } } })));
    assert.equal(res.status, 401);
    assert.equal((res.body.error as { code: string }).code, "unauthorized");
  });

  it("rejects unknown source types and bad tags", async () => {
    const { app } = makeApp();
    const badSource = await json(await app.fetch(req("POST", "/v1/jobs", { token: ADMIN, body: { source: { type: "ftp" } } })));
    assert.equal(badSource.status, 400);
    const badTag = await json(
      await app.fetch(
        req("POST", "/v1/jobs", { token: ADMIN, body: { source: { type: "github-public", repo: "a/b" }, tag: "NOT A TAG!!" } }),
      ),
    );
    assert.equal(badTag.status, 400);
  });

  it("enforces upload file count and byte caps", async () => {
    const { app } = makeApp();
    const files = Array.from({ length: 501 }, (_, i) => ({ path: `f${i}.txt`, sha256: "x", content_b64: "eA==" }));
    const tooMany = await json(
      await app.fetch(req("POST", "/v1/jobs", { token: ADMIN, body: { source: { type: "upload", files } } })),
    );
    assert.equal(tooMany.status, 400);
    assert.equal((tooMany.body.error as { code: string }).code, "files-capped");

    const big = "A".repeat(3 * 1024 * 1024); // ~2.25 MiB decoded
    const tooBig = await json(
      await app.fetch(
        req("POST", "/v1/jobs", { token: ADMIN, body: { source: { type: "upload", files: [{ path: "big.bin", sha256: "x", content_b64: big }] } } }),
      ),
    );
    assert.equal(tooBig.status, 400);
  });

  it("claims the oldest queued job, or 204 when empty", async () => {
    const { app } = makeApp();
    const empty = await app.fetch(req("GET", "/v1/jobs/next", { token: RUNNER }));
    assert.equal(empty.status, 204);
    await app.fetch(req("POST", "/v1/jobs", { token: ADMIN, body: { source: { type: "github-public", repo: "a/b" } } }));
    const claimed = await json(await app.fetch(req("GET", "/v1/jobs/next", { token: RUNNER })));
    assert.equal(claimed.status, 200);
    assert.equal(claimed.body.status, "claimed");
    const again = await app.fetch(req("GET", "/v1/jobs/next", { token: RUNNER }));
    assert.equal(again.status, 204); // lease held, not re-claimable
  });

  it("claim response carries the full source for the runner", async () => {
    const { app } = makeApp();
    await app.fetch(
      req("POST", "/v1/jobs", {
        token: ADMIN,
        body: {
          source: {
            type: "upload",
            files: [{ path: "README.md", sha256: "x", content_b64: "eA==" }],
            changed_files: ["README.md"],
          },
          tag: "acme/demo",
          base_version: 2,
        },
      }),
    );
    const claimed = await json(await app.fetch(req("GET", "/v1/jobs/next", { token: RUNNER })));
    assert.equal(claimed.status, 200);
    const source = claimed.body.source as Record<string, unknown>;
    assert.equal(source.type, "upload");
    assert.equal((source.files as unknown[]).length, 1);
    assert.equal(claimed.body.base_version, 2);
    assert.deepEqual(claimed.body.changed_files, ["README.md"]);
    // List/get views stay lean: no source blobs for dashboard readers.
    const jobId = claimed.body.job_id as string;
    const fetched = await json(await app.fetch(req("GET", `/v1/jobs/${jobId}`)));
    assert.equal("source" in fetched.body, false);
  });

  it("gates claim/heartbeat/fail on runner scope (admin passes)", async () => {
    const { app } = makeApp();
    for (const [method, path] of [["GET", "/v1/jobs/next"], ["POST", "/v1/jobs/x/heartbeat"], ["POST", "/v1/jobs/x/fail"]] as const) {
      const anon = await json(await app.fetch(req(method, path)));
      assert.equal(anon.status, 403);
      assert.equal((anon.body.error as { code: string }).code, "forbidden");
      const admin = await app.fetch(req(method, path, { token: ADMIN }));
      assert.notEqual(admin.status, 403); // admin scope passes the runner gate
    }
  });

  it("re-queues jobs whose lease expired", async () => {
    const { app, store } = makeApp();
    await app.fetch(req("POST", "/v1/jobs", { token: ADMIN, body: { source: { type: "github-public", repo: "a/b" } } }));
    const first = await json(await app.fetch(req("GET", "/v1/jobs/next", { token: RUNNER })));
    const jobId = first.body.job_id as string;
    // Expire the lease directly, then claim again: same job returns to the pool.
    await store.heartbeat(jobId, new Date(Date.now() - 1000).toISOString());
    const second = await json(await app.fetch(req("GET", "/v1/jobs/next", { token: RUNNER })));
    assert.equal(second.status, 200);
    assert.equal(second.body.job_id, jobId);
  });

  it("heartbeats extend the lease; fail marks terminal with the error", async () => {
    const { app } = makeApp();
    await app.fetch(req("POST", "/v1/jobs", { token: ADMIN, body: { source: { type: "github-public", repo: "a/b" } } }));
    const claimed = await json(await app.fetch(req("GET", "/v1/jobs/next", { token: RUNNER })));
    const jobId = claimed.body.job_id as string;
    const hb = await json(await app.fetch(req("POST", `/v1/jobs/${jobId}/heartbeat`, { token: RUNNER })));
    assert.equal(hb.status, 200);
    assert.ok(hb.body.lease_until);
    const failed = await json(
      await app.fetch(req("POST", `/v1/jobs/${jobId}/fail`, { token: RUNNER, body: { error: "boom" } })),
    );
    assert.equal(failed.status, 200);
    const view = await json(await app.fetch(req("GET", `/v1/jobs/${jobId}`)));
    assert.equal(view.body.status, "failed");
    assert.equal(view.body.error, "boom");
  });

  it("lists jobs with tag/status filters and paging", async () => {
    const { app } = makeApp();
    for (let i = 0; i < 3; i++) {
      await app.fetch(
        req("POST", "/v1/jobs", { token: ADMIN, body: { source: { type: "github-public", repo: "a/b" }, tag: "a/b" } }),
      );
    }
    const list = await json(await app.fetch(req("GET", "/v1/jobs?tag=a/b&status=queued")));
    assert.equal(list.status, 200);
    assert.equal((list.body.items as unknown[]).length, 3);
    assert.equal(list.body.next_cursor, null);
    const badCursor = await json(await app.fetch(req("GET", "/v1/jobs?cursor=nope")));
    assert.equal(badCursor.status, 400);
  });
});
