import { describe, it } from "node:test";
import assert from "node:assert/strict";
import { json, makeApp, publishSkill, req } from "./helpers.ts";

function rpc(method: string, params: unknown, id: unknown = 1, token?: string): Request {
  return req("POST", "/mcp", { body: { jsonrpc: "2.0", id, method, params }, token });
}

function rpcCode(body: Record<string, unknown>): number {
  return (body.error as { code: number }).code;
}

describe("mcp", () => {
  it("answers initialize and ping", async () => {
    const { app } = makeApp();
    const init = await json(await app.fetch(rpc("initialize", { protocolVersion: "2026-07-28" })));
    assert.equal(init.status, 200);
    const result = init.body.result as { serverInfo: { name: string }; capabilities: unknown };
    assert.equal(result.serverInfo.name, "skillgen-registry");
    assert.ok(result.capabilities);
    const ping = await json(await app.fetch(rpc("ping", {})));
    assert.deepEqual(ping.body.result, {});
  });

  it("lists the four contract tools", async () => {
    const { app } = makeApp();
    const res = await json(await app.fetch(rpc("tools/list", {})));
    const tools = (res.body.result as { tools: Array<{ name: string }> }).tools;
    assert.deepEqual(
      tools.map((t) => t.name).sort(),
      ["fetch_bundle_url", "get_manifest", "list_skills", "read_file"],
    );
  });

  it("calls list_skills, get_manifest, read_file, fetch_bundle_url", async () => {
    const { app } = makeApp();
    await publishSkill(app, { tag: "acme/demo" });
    const list = await json(await app.fetch(rpc("tools/call", { name: "list_skills", arguments: {} })));
    const listText = ((list.body.result as { content: Array<{ text: string }> }).content[0].text);
    assert.match(listText, /acme\/demo/);

    const manifest = await json(await app.fetch(rpc("tools/call", { name: "get_manifest", arguments: { tag: "acme/demo" } })));
    assert.match((manifest.body.result as { content: Array<{ text: string }> }).content[0].text, /"version": 1/);

    const file = await json(
      await app.fetch(rpc("tools/call", { name: "read_file", arguments: { tag: "acme/demo", path: "SKILL.md" } })),
    );
    assert.match((file.body.result as { content: Array<{ text: string }> }).content[0].text, /v1 content/);

    const bundle = await json(await app.fetch(rpc("tools/call", { name: "fetch_bundle_url", arguments: { tag: "acme/demo" } })));
    assert.match(
      (bundle.body.result as { content: Array<{ text: string }> }).content[0].text,
      /https:\/\/cdn\.skillgen\.dev\/s\/acme\/demo\/v:1\/skill\.tgz/,
    );
  });

  it("answers notifications with 202 and rejects bad JSON-RPC", async () => {
    const { app } = makeApp();
    const notif = await app.fetch(req("POST", "/mcp", { body: { jsonrpc: "2.0", method: "notifications/initialized" } }));
    assert.equal(notif.status, 202);
    const bad = await json(await app.fetch(req("POST", "/mcp", { body: "not-json{{{" })));
    assert.equal(rpcCode(bad.body), -32700);
    const unknown = await json(await app.fetch(rpc("resources/read", {})));
    assert.equal(rpcCode(unknown.body), -32601);
    const unknownTool = await json(await app.fetch(rpc("tools/call", { name: "nope", arguments: {} })));
    assert.equal(rpcCode(unknownTool.body), -32602);
  });

  it("enforces private-skill visibility on tools", async () => {
    const { app, store } = makeApp();
    await store.reserveSkill("acme/secret", "u1", "private", null);
    const res = await json(await app.fetch(rpc("tools/call", { name: "get_manifest", arguments: { tag: "acme/secret" } })));
    assert.equal(rpcCode(res.body), -32003);
  });
});
