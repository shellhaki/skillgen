// Docs loader: renders Markdown from docs/ at build time, with a sample
// fallback when the source is unavailable. Server-only (reads the filesystem).
import { readFileSync, existsSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';
import { marked } from 'marked';
import { SAMPLE_PAGES } from './sample-docs.js';

const here = dirname(fileURLToPath(import.meta.url));
const docsDir = join(here, '..', '..', '..', 'docs');

marked.setOptions({ gfm: true, breaks: false });

function rewriteLinks(html, currentSlug) {
  // Rewrite sibling .md links to docs routes; leave absolute URLs alone.
  return html.replace(/href="([^"]+)"/g, (match, target) => {
    if (/^(https?:|mailto:|#|\/)/.test(target)) return match;
    const slug = target.replace(/\.md(#.*)?$/, '$1').replace(/\.md$/, '');
    void currentSlug;
    return `href="/docs/${slug}"`;
  });
}

function render(markdown, slug) {
  const html = marked.parse(markdown);
  return rewriteLinks(html, slug);
}

function titleOf(markdown, fallback) {
  const m = markdown.match(/^#\s+(.+)$/m);
  return m ? m[1].trim() : fallback;
}

export function docsAvailable() {
  return existsSync(join(docsDir, 'nav.json'));
}

export function getNav() {
  if (!docsAvailable()) {
    return SAMPLE_PAGES.map((p) => ({ slug: p.slug, title: p.title }));
  }
  const nav = JSON.parse(readFileSync(join(docsDir, 'nav.json'), 'utf8'));
  return nav.pages.map((p) => ({ slug: p.slug, title: p.title, file: p.file }));
}

export function getPage(slug) {
  if (!docsAvailable()) {
    const sample = SAMPLE_PAGES.find((p) => p.slug === slug);
    if (!sample) return null;
    return { slug, title: sample.title, html: render(sample.body, slug), sample: true };
  }
  const nav = JSON.parse(readFileSync(join(docsDir, 'nav.json'), 'utf8'));
  const entry = nav.pages.find((p) => p.slug === slug);
  if (!entry) return null;
  const file = join(docsDir, entry.file);
  if (!existsSync(file)) return null;
  const markdown = readFileSync(file, 'utf8');
  return {
    slug,
    title: entry.title ?? titleOf(markdown, slug),
    html: render(markdown, slug),
    sample: false,
  };
}

export function isSampleBuild() {
  return !docsAvailable();
}
