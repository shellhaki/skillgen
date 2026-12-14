import { describe, it } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync, existsSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = join(dirname(fileURLToPath(import.meta.url)), '..');
const brandDir = join(root, '..', '..', 'brand');

describe('brand sync', () => {
  it('tokens.css carries the token palette', () => {
    const css = readFileSync(join(root, 'styles', 'tokens.css'), 'utf8');
    for (const token of ['--ember-600: #D14E12', '--ink-900: #141B29', '--font-sans:', '--radius-md: 10px']) {
      assert.ok(css.includes(token), `missing ${token}`);
    }
    assert.ok(css.includes('prefers-color-scheme: dark'), 'missing dark scheme');
  });

  it('public brand assets exist', () => {
    for (const rel of [
      'public/brand/svg/mark.svg',
      'public/brand/svg/mark-mono.svg',
      'public/brand/svg/lockup-horizontal.svg',
      'public/brand/svg/favicon.svg',
      'public/favicon.ico',
      'public/favicon.svg',
      'public/apple-touch-icon.png',
    ]) {
      assert.ok(existsSync(join(root, rel)), `missing ${rel}`);
    }
  });

  it('tracks the brand tokens version', () => {
    const tokens = JSON.parse(readFileSync(join(brandDir, 'tokens.json'), 'utf8'));
    assert.equal(tokens.brand, 'skillgen');
    assert.ok(tokens.version >= 1);
  });
});

describe('routes', () => {
  it('expected app routes exist', () => {
    for (const rel of [
      'app/page.jsx',
      'app/docs/page.jsx',
      'app/docs/[slug]/page.jsx',
      'app/dashboard/page.jsx',
      'app/dashboard/skill/page.jsx',
      'app/dashboard/job/page.jsx',
      'app/dashboard/jobs/page.jsx',
      'app/dashboard/submit/page.jsx',
      'app/dashboard/tokens/page.jsx',
    ]) {
      assert.ok(existsSync(join(root, rel)), `missing ${rel}`);
    }
  });

  it('builds a static export under the frozen npm name', () => {
    const config = readFileSync(join(root, 'next.config.mjs'), 'utf8');
    assert.ok(config.includes("output: 'export'"), 'static export required');
    const pkg = JSON.parse(readFileSync(join(root, 'package.json'), 'utf8'));
    assert.equal(pkg.name, '@hstack/skillgen-web');
  });
});
