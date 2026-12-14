import { describe, it } from 'node:test';
import assert from 'node:assert/strict';
import { getNav, getPage, isSampleBuild } from '../lib/docs.js';
import { SAMPLE_PAGES } from '../lib/sample-docs.js';

describe('docs loader', () => {
  it('lists nav pages with slugs and titles', () => {
    const nav = getNav();
    assert.ok(nav.length >= 2, 'want at least the sample pages');
    for (const p of nav) {
      assert.ok(p.slug && p.title, JSON.stringify(p));
    }
  });

  it('renders every nav page to html with a heading', () => {
    for (const p of getNav()) {
      const page = getPage(p.slug);
      assert.ok(page, `missing page ${p.slug}`);
      assert.match(page.html, /<h1/, `no h1 in ${p.slug}`);
    }
  });

  it('rewrites sibling .md links to docs routes', () => {
    for (const p of getNav()) {
      const page = getPage(p.slug);
      assert.ok(!/href="[^"]*\.md/.test(page.html), `.md link leaked in ${p.slug}`);
    }
  });

  it('returns null for unknown slugs', () => {
    assert.equal(getPage('no-such-page'), null);
  });

  it('sample fallback covers the core pages', () => {
    const slugs = SAMPLE_PAGES.map((p) => p.slug);
    assert.ok(slugs.includes('getting-started'));
    assert.ok(slugs.includes('concepts'));
  });

  it('uses real docs when the source is present', () => {
    // In this checkout docs/ exists, so the build is not a sample build.
    assert.equal(isSampleBuild(), false);
    const slugs = getNav().map((p) => p.slug);
    assert.ok(slugs.includes('getting-started'));
    assert.ok(slugs.includes('registry-api'));
  });
});
