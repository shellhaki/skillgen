import { describe, it } from "node:test";
import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import { ADMIN, json, makeApp, publishSkill, req } from "./helpers.ts";

describe("skills", () => {
  it("reserves a tag, then reports 409 on double reserve", async () => {
    const { app } = makeApp();
    const first = await json(await app.fetch(req("POST", "/v1/skills/acme/new/reserve", { token: ADMIN })));
    assert.equal(first.status, 201);
    const second = await json(await app.fetch(req("POST", "/v1/skills/acme/new/reserve", { token: ADMIN })));
    assert.equal(second.status, 409);
    assert.equal((second.body.error as { code: string }).code, "tag-taken");
  });

  it("lists public skills with latest versions and q filter", async () => {
    const { app } = makeApp();
    await publishSkill(app, { tag: "acme/demo" });
    const list = await json(await app.fetch(req("GET", "/v1/skills")));
    assert.equal(list.status, 200);
    const items = list.body.items as Array<{ tag: string; latest_version: number }>;
    assert.equal(items.length, 1);
    assert.equal(items[0].tag, "acme/demo");
    assert.equal(items[0].latest_version, 1);
    const filtered = await json(await app.fetch(req("GET", "/v1/skills?q=zzz-no-match")));
    assert.equal((filtered.body.items as unknown[]).length, 0);
  });

  it("shows metadata plus the version list", async () => {
    const { app } = makeApp();
    await publishSkill(app, { tag: "acme/demo" });
    await publishSkill(app, { tag: "acme/demo" });
    const meta = await json(await app.fetch(req("GET", "/v1/skills/acme/demo")));
    assert.equal(meta.status, 200);
    assert.equal((meta.body.versions as unknown[]).length, 2);
    const missing = await json(await app.fetch(req("GET", "/v1/skills/acme/ghost")));
    assert.equal(missing.status, 404);
  });

  it("hides private skills without a grant, shows them with one", async () => {
    const { app, store } = makeApp();
    await store.reserveSkill("acme/secret", "user-1", "private", null);
    // User token that has no grant.
    const outsiderHash = createHash("sha256").update("outsider-token", "utf-8").digest("hex");
    store.tokens.set(outsiderHash, { id: "t1", user_id: "user-2", scope: "user", hash: outsiderHash, created_at: new Date().toISOString() });
    const denied = await json(await app.fetch(req("GET", "/v1/skills/acme/secret", { token: "outsider-token" })));
    assert.equal(denied.status, 403);
    const anonList = await json(await app.fetch(req("GET", "/v1/skills")));
    assert.equal((anonList.body.items as unknown[]).length, 0);
    // Grant user-2 access: now visible.
    store.grants.add("acme/secret\0user-2");
    const allowed = await json(await app.fetch(req("GET", "/v1/skills/acme/secret", { token: "outsider-token" })));
    assert.equal(allowed.status, 200);
    const adminSees = await json(await app.fetch(req("GET", "/v1/skills/acme/secret", { token: ADMIN })));
    assert.equal(adminSees.status, 200);
  });
});
