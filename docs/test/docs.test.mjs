import assert from "node:assert/strict";
import { readdirSync, readFileSync, existsSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import { describe, it } from "node:test";
import { fileURLToPath } from "node:url";

const dir = dirname(fileURLToPath(import.meta.url)); // docs/test
const docs = dirname(dir); // docs/
const read = (f) => readFileSync(join(docs, f), "utf8");
const nav = JSON.parse(read("nav.json"));

const stripFences = (s) => s.replace(/```[\s\S]*?```/g, "");
const headingsOf = (s) =>
  stripFences(s)
    .split("\n")
    .filter((l) => /^#{1,6} /.test(l))
    .map((l) => l.replace(/^#{1,6} /, ""));
const anchorOf = (h) =>
  h
    .replace(/`([^`]*)`/g, "$1")
    .replace(/\[([^\]]*)\]\([^)]*\)/g, "$1")
    .toLowerCase()
    .replace(/[^a-z0-9 _-]/g, "")
    .replace(/\s+/g, "-");

describe("nav.json", () => {
  it("lists every page exactly once", () => {
    const files = readdirSync(docs).filter(
      (f) => f.endsWith(".md") && f !== "README.md",
    );
    const listed = nav.pages.map((p) => p.file);
    assert.deepEqual([...listed].sort(), [...files].sort());
    assert.equal(new Set(listed).size, listed.length, "duplicate nav entry");
    assert.equal(
      new Set(nav.pages.map((p) => p.slug)).size,
      nav.pages.length,
      "duplicate slug",
    );
  });

  it("has slug, title, file on every entry", () => {
    for (const p of nav.pages) {
      assert.ok(p.slug && p.title && p.file, JSON.stringify(p));
      assert.ok(existsSync(join(docs, p.file)), `missing ${p.file}`);
    }
  });

  it("titles match each page's first heading", () => {
    for (const p of nav.pages) {
      const first = headingsOf(read(p.file))[0];
      assert.equal(first, p.title, `${p.file}: title mismatch`);
    }
  });

  it("is referenced by the README map", () => {
    const readme = read("README.md");
    for (const p of nav.pages) assert.ok(readme.includes(p.slug), p.slug);
  });
});

describe("links", () => {
  it("resolve to existing files and anchors", () => {
    const problems = [];
    for (const p of nav.pages) {
      const body = stripFences(read(p.file));
      for (const m of body.matchAll(/\[[^\]]*\]\(([^)\s]+)\)/g)) {
        const target = m[1];
        if (/^(https?:|mailto:)/.test(target)) continue;
        const [path, frag] = target.split("#");
        const file = path === "" ? p.file : path;
        const abs = resolve(join(docs, dirname(p.file)), file);
        if (!abs.startsWith(docs) || !existsSync(abs)) {
          problems.push(`${p.file}: dead link ${target}`);
          continue;
        }
        if (frag) {
          const anchors = headingsOf(readFileSync(abs, "utf8")).map(anchorOf);
          if (!anchors.includes(frag.toLowerCase()))
            problems.push(`${p.file}: dead anchor ${target}`);
        }
      }
    }
    assert.deepEqual(problems, []);
  });

  it("uses only example or loopback hosts for absolute URLs", () => {
    const allowed = new Set([
      "registry.skillgen.dev",
      "cdn.skillgen.dev",
      "127.0.0.1",
      "localhost",
    ]);
    const problems = [];
    for (const p of [...nav.pages.map((x) => x.file), "README.md"]) {
      for (const m of read(p).matchAll(/https?:\/\/([A-Za-z0-9.-]+)/g)) {
        if (!allowed.has(m[1])) problems.push(`${p}: ${m[0]}`);
      }
    }
    assert.deepEqual(problems, []);
  });
});

describe("hygiene", () => {
  it("has balanced code fences", () => {
    for (const p of [...nav.pages.map((x) => x.file), "README.md"]) {
      const count = (read(p).match(/```/g) || []).length;
      assert.equal(count % 2, 0, `${p}: unbalanced fences`);
    }
  });

  it("contains no secret values", () => {
    const problems = [];
    for (const p of [...nav.pages.map((x) => x.file), "README.md"]) {
      for (const line of read(p).split("\n")) {
        const m = line.match(
          /\b[A-Z_]*(TOKEN|SECRET|KEY|PASSWORD)\b\s*[=:]\s*(\S+)/,
        );
        if (m && !/[<>{}$"'`]/.test(m[2]) && m[2] !== "…" && m[2] !== "...")
          problems.push(`${p}: ${line.trim()}`);
        if (/BEGIN .*PRIVATE KEY/.test(line)) problems.push(`${p}: key block`);
      }
    }
    assert.deepEqual(problems, []);
    assert.ok(!existsSync(join(docs, ".env")), "docs/.env must not exist");
  });

  it("has no placeholder or draft markers", () => {
    const banned = ["TODO", "FIXME", "lorem", "/v2/", "TBD"];
    const problems = [];
    for (const p of [...nav.pages.map((x) => x.file), "README.md"]) {
      for (const b of banned) if (read(p).includes(b)) problems.push(`${p}: ${b}`);
    }
    assert.deepEqual(problems, []);
  });
});

describe("contract coverage", () => {
  const corpus = () =>
    nav.pages.map((p) => read(p.file)).join("\n") + "\n" + read("README.md");
  // Spot-checks that docs repeat the frozen contracts faithfully. Each string
  // below is quoted verbatim from contracts/ or .env.example.
  const required = [
    "409 tag-taken",
    "/v1/jobs",
    "/v1/skills",
    "/v1/github/webhook",
    "POST /mcp",
    "muse-ember-1.1",
    "queued → claimed",
    "github.com/shellhaki/skillgen/cli",
    "github.com/shellhaki/skillgen/runner",
    "@hstack/skillgen-registry",
    "@hstack/skillgen-web",
    "skills/<tag>/v<N>/<path>",
    "max-age=31536000, immutable",
    "max-age=60",
    "500 files / 2 MiB",
    "list_skills",
    "get_manifest",
    "read_file",
    "fetch_bundle_url",
    "{error: {code, message}}",
    "next_cursor",
    "RUNNER_TOKEN",
    "GITHUB_WEBHOOK_SECRET",
    "MODEL_API_KEY",
    "RUNNER_DRY_RUN",
    "Authorization: Bearer <token>",
    "local/<name>",
    "<owner>/<repo>",
    "204",
    "github-public",
    "github-private",
    "`upload`",
    "base_version",
    "delete-after timer",
    "commit cache",
    "tokens.json",
    "static export",
  ];
  for (const s of required) {
    it(`covers ${s}`, () => {
      assert.ok(corpus().includes(s), `missing: ${s}`);
    });
  }
});
