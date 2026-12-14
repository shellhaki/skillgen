import { describe, it } from "node:test";
import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import { ADMIN, json, makeApp, publishSkill, req } from "./helpers.ts";

describe("delivery", () => {
  it("serves latest with short cache and v:N immutable", async () => {
    const { app } = makeApp();
    await publishSkill(app, { tag: "acme/demo" });
    const latest = await app.fetch(req("GET", "/s/acme/demo/latest/SKILL.md"));
    assert.equal(latest.status, 200);
    assert.equal(latest.headers.get("cache-control"), "public, max-age=60");
    assert.equal(latest.headers.get("x-skillgen-version"), "1");
    assert.match(await latest.text(), /v1 content/);
    const pinned = await app.fetch(req("GET", "/s/acme/demo/v:1/SKILL.md"));
    assert.equal(pinned.status, 200);
    assert.equal(pinned.headers.get("cache-control"), "public, max-age=31536000, immutable");
  });

  it("answers HEAD with headers and no body", async () => {
    const { app } = makeApp();
    await publishSkill(app, { tag: "acme/demo" });
    const head = await app.fetch(req("HEAD", "/s/acme/demo/latest/SKILL.md"));
    assert.equal(head.status, 200);
    assert.equal(head.headers.get("cache-control"), "public, max-age=60");
    assert.equal(await head.text(), "");
  });

  it("latest follows new publishes while v:N stays pinned", async () => {
    const { app } = makeApp();
    await publishSkill(app, { tag: "acme/demo" });
    await publishSkill(app, { tag: "acme/demo" });
    const latest = await app.fetch(req("GET", "/s/acme/demo/latest/SKILL.md"));
    assert.equal(latest.headers.get("x-skillgen-version"), "2");
    const pinned = await app.fetch(req("GET", "/s/acme/demo/v:1/SKILL.md"));
    assert.match(await pinned.text(), /v1 content/);
  });

  it("serves manifest.json and skill.tgz", async () => {
    const { app } = makeApp();
    await publishSkill(app, { tag: "acme/demo" });
    const manifest = await json(await app.fetch(req("GET", "/s/acme/demo/latest/manifest.json")));
    assert.equal(manifest.status, 200);
    assert.equal(manifest.body.tag, "acme/demo");
    const bundle = await app.fetch(req("GET", "/s/acme/demo/latest/skill.tgz"));
    assert.equal(bundle.status, 200);
    assert.match(await bundle.text(), /fake-tgz-bytes/);
  });

  it("404s unknown tags, versions, and files; 400s bad paths", async () => {
    const { app } = makeApp();
    await publishSkill(app, { tag: "acme/demo" });
    assert.equal((await app.fetch(req("GET", "/s/acme/ghost/latest/SKILL.md"))).status, 404);
    assert.equal((await app.fetch(req("GET", "/s/acme/demo/v:99/SKILL.md"))).status, 404);
    assert.equal((await app.fetch(req("GET", "/s/acme/demo/latest/nope.md"))).status, 404);
    assert.equal((await app.fetch(req("GET", "/s/acme/demo/SKILL.md"))).status, 400);
  });

  it("gates private skills on grants", async () => {
    const { app, store } = makeApp();
    await store.reserveSkill("acme/secret", "user-1", "private", null);
    const denied = await json(await app.fetch(req("GET", "/s/acme/secret/latest/SKILL.md")));
    assert.equal(denied.status, 403); // private + no versions: still 403, not existence leak
    const outsiderHash = createHash("sha256").update("tok", "utf-8").digest("hex");
    store.tokens.set(outsiderHash, { id: "t1", user_id: "u9", scope: "user", hash: outsiderHash, created_at: new Date().toISOString() });
    const stillDenied = await json(await app.fetch(req("GET", "/s/acme/secret/latest/SKILL.md", { token: "tok" })));
    assert.equal(stillDenied.status, 403);
    store.grants.add("acme/secret\0u9");
    const granted = await json(await app.fetch(req("GET", "/s/acme/secret/latest/SKILL.md", { token: "tok" })));
    assert.equal(granted.status, 404); // granted: existence revealed, but no versions yet
    assert.equal((granted.body.error as { code: string }).code, "no-versions");
  });
});
