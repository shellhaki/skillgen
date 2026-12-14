// Raw-markdown preview for local review only. Real rendering is owned by
// w/web (Next.js); this just serves the files plus a nav index.
import { readFileSync, existsSync } from "node:fs";
import { createServer } from "node:http";
import { dirname, join, normalize } from "node:path";
import { fileURLToPath } from "node:url";

const docs = dirname(fileURLToPath(import.meta.url));
const port = Number(process.env.PORT || 18716);
const nav = JSON.parse(readFileSync(join(docs, "nav.json"), "utf8"));

const esc = (s) =>
  s.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;");
const index = `<!doctype html><meta charset=utf-8><title>skillgen docs</title>
<h1>skillgen docs (raw preview)</h1><ol>${nav.pages
  .map((p) => `<li><a href="/${p.file}">${esc(p.title)}</a></li>`)
  .join("")}</ol>`;

createServer((req, res) => {
  const path = normalize(decodeURIComponent(req.url.split("?")[0]));
  if (path === "/") {
    res.writeHead(200, { "content-type": "text/html; charset=utf-8" });
    res.end(index);
    return;
  }
  const file = join(docs, path.slice(1));
  if (!file.startsWith(docs) || !existsSync(file) || !/\.(md|json)$/.test(file)) {
    res.writeHead(404, { "content-type": "text/plain" });
    res.end("not found\n");
    return;
  }
  res.writeHead(200, {
    "content-type": file.endsWith(".json")
      ? "application/json; charset=utf-8"
      : "text/markdown; charset=utf-8",
  });
  res.end(readFileSync(file));
}).listen(port, "127.0.0.1", () =>
  console.log(`docs preview: http://127.0.0.1:${port}`),
);
