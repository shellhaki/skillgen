import { describe, it } from "node:test";
import assert from "node:assert/strict";
import { ADMIN, RUNNER, json, makeApp, publishSkill, req, sha256HexText } from "./helpers.ts";

describe("publish (complete)", () => {
  it("publishes version 1, reserves the tag, and completes the job", async () => {
    const { app } = makeApp();
    const { tag, version, jobId } = await publishSkill(app, { tag: "acme/demo" });
    assert.equal(version, 1);
    const view = await json(await app.fetch(req("GET", `/v1/jobs/${jobId}`)));
    assert.equal(view.body.status, "done");
    assert.equal(view.body.tag, tag);
    assert.equal(view.body.version, 1);
    assert.ok(view.body.manifest);
  });

  it("assigns incrementing versions on update jobs", async () => {
    const { app } = makeApp();
    await publishSkill(app, { tag: "acme/demo" });
    const second = await publishSkill(app, { tag: "acme/demo" });
    assert.equal(second.version, 2);
  });

  it("rejects sha256 mismatches and unknown files", async () => {
    const { app } = makeApp();
    const created = await json(
      await app.fetch(req("POST", "/v1/jobs", { token: ADMIN, body: { source: { type: "github-public", repo: "a/b" }, tag: "a/b" } })),
    );
    const jobId = created.body.job_id as string;
    await app.fetch(req("GET", "/v1/jobs/next", { token: RUNNER }));
    const bad = await json(
      await app.fetch(
        req("POST", `/v1/jobs/${jobId}/complete`, {
          token: RUNNER,
          body: {
            manifest: {
              skill: "b",
              tag: "a/b",
              version: 1,
              entry: "SKILL.md",
              files: [
                { path: "SKILL.md", size: 5, sha256: "0".repeat(64) },
                { path: "manifest.json", size: 1, sha256: "0".repeat(64) },
              ],
            },
            files: [
              { path: "SKILL.md", content: "hello" },
              { path: "manifest.json", content: JSON.stringify({ skill: "b", tag: "a/b", version: 1 }) },
            ],
          },
        }),
      ),
    );
    assert.equal(bad.status, 400);
    assert.equal((bad.body.error as { code: string }).code, "hash-mismatch");
  });

  it("tolerates a stale skill.tgz entry (bundle-hash exception)", async () => {
    const { app } = makeApp();
    const created = await json(
      await app.fetch(req("POST", "/v1/jobs", { token: ADMIN, body: { source: { type: "github-public", repo: "a/b" }, tag: "a/b" } })),
    );
    const jobId = created.body.job_id as string;
    await app.fetch(req("GET", "/v1/jobs/next", { token: RUNNER }));
    const skillMd = "# b\n";
    const tgz = "pretend-gzip-bytes";
    const manifest = {
      skill: "b",
      tag: "a/b",
      version: 1,
      entry: "SKILL.md",
      bundle: "skill.tgz",
      files: [
        { path: "SKILL.md", size: skillMd.length, sha256: sha256HexText(skillMd) },
        { path: "manifest.json", size: 200, sha256: "0".repeat(64) },
        // Preliminary value on purpose: nothing like the uploaded bytes.
        { path: "skill.tgz", size: 1, sha256: "f".repeat(64) },
      ],
    };
    const res = await json(
      await app.fetch(
        req("POST", `/v1/jobs/${jobId}/complete`, {
          token: RUNNER,
          body: {
            manifest,
            files: [
              { path: "SKILL.md", content: skillMd },
              { path: "manifest.json", content: JSON.stringify({ ...manifest, skill: "b" }) },
              { path: "skill.tgz", content: tgz },
            ],
          },
        }),
      ),
    );
    assert.equal(res.status, 200);
    // ...while every other file is still verified.
    const view = await json(await app.fetch(req("GET", `/v1/jobs/${jobId}`)));
    assert.equal(view.body.status, "done");
  });

  it("returns 409 tag-taken on a fresh publish to a reserved tag", async () => {
    const { app } = makeApp();
    await publishSkill(app, { tag: "acme/demo" });
    // A new job with no tag and no base_version publishing to the taken tag.
    const created = await json(
      await app.fetch(req("POST", "/v1/jobs", { token: ADMIN, body: { source: { type: "github-public", repo: "evil/fork" } } })),
    );
    const jobId = created.body.job_id as string;
    await app.fetch(req("GET", "/v1/jobs/next", { token: RUNNER }));
    const skillMd = "# hijack\n";
    const manifest = {
      skill: "demo",
      tag: "acme/demo",
      version: 2,
      entry: "SKILL.md",
      files: [
        { path: "SKILL.md", size: skillMd.length, sha256: sha256HexText(skillMd) },
        { path: "manifest.json", size: 0, sha256: "0".repeat(64) },
      ],
    };
    const res = await json(
      await app.fetch(
        req("POST", `/v1/jobs/${jobId}/complete`, {
          token: RUNNER,
          body: { manifest, files: [{ path: "SKILL.md", content: skillMd }, { path: "manifest.json", content: JSON.stringify(manifest) }] },
        }),
      ),
    );
    assert.equal(res.status, 409);
    assert.equal((res.body.error as { code: string }).code, "tag-taken");
  });

  it("returns 409 version-mismatch when the runner is stale", async () => {
    const { app } = makeApp();
    await publishSkill(app, { tag: "acme/demo" });
    const created = await json(
      await app.fetch(req("POST", "/v1/jobs", { token: ADMIN, body: { source: { type: "github-public", repo: "acme/demo" }, tag: "acme/demo" } })),
    );
    const jobId = created.body.job_id as string;
    await app.fetch(req("GET", "/v1/jobs/next", { token: RUNNER }));
    const skillMd = "# stale\n";
    const manifest = {
      skill: "demo",
      tag: "acme/demo",
      version: 1, // stale: v1 already published
      entry: "SKILL.md",
      files: [
        { path: "SKILL.md", size: skillMd.length, sha256: sha256HexText(skillMd) },
        { path: "manifest.json", size: 0, sha256: "0".repeat(64) },
      ],
    };
    const res = await json(
      await app.fetch(
        req("POST", `/v1/jobs/${jobId}/complete`, {
          token: RUNNER,
          body: { manifest, files: [{ path: "SKILL.md", content: skillMd }, { path: "manifest.json", content: JSON.stringify(manifest) }] },
        }),
      ),
    );
    assert.equal(res.status, 409);
    assert.equal((res.body.error as { code: string }).code, "version-mismatch");
  });

  it("rejects completing a terminal job twice", async () => {
    const { app } = makeApp();
    const { jobId } = await publishSkill(app, { tag: "acme/demo" });
    const res = await json(
      await app.fetch(req("POST", `/v1/jobs/${jobId}/complete`, { token: RUNNER, body: { manifest: {}, files: [] } })),
    );
    assert.equal(res.status, 409);
    assert.equal((res.body.error as { code: string }).code, "job-terminal");
  });
});
