import { describe, it, before, after } from 'node:test';
import assert from 'node:assert/strict';
import { createServer } from 'node:http';

describe('registry client', async () => {
  let server;
  let base;
  before(async () => {
    server = createServer((req, res) => {
      if (req.url === '/v1/skills') {
        if (req.headers.authorization !== 'Bearer t') {
          res.writeHead(401, { 'content-type': 'application/json' });
          res.end(JSON.stringify({ error: { code: 'unauthorized', message: 'no' } }));
          return;
        }
        res.writeHead(200, { 'content-type': 'application/json' });
        res.end(JSON.stringify({ items: [{ tag: 'a/b' }], next_cursor: null }));
      } else if (req.url === '/v1/empty') {
        res.writeHead(204);
        res.end();
      } else if (req.url === '/v1/taken') {
        res.writeHead(409, { 'content-type': 'application/json' });
        res.end(JSON.stringify({ error: { code: 'tag-taken', message: 'taken' } }));
      } else {
        res.writeHead(404, { 'content-type': 'application/json' });
        res.end(JSON.stringify({ error: { code: 'not-found', message: 'nf' } }));
      }
    });
    await new Promise((resolve) => server.listen(0, '127.0.0.1', resolve));
    base = `http://127.0.0.1:${server.address().port}`;
    process.env.NEXT_PUBLIC_REGISTRY_URL = base;
  });
  after(() => server.close());

  // Import after env is set (modules read env lazily, so order is flexible).
  const { api, authHeaders, listSkills, DEMO_SKILLS, DEMO_NOTICE } = await import('../lib/registry.js');

  it('builds auth headers', () => {
    assert.equal(authHeaders('t').authorization, 'Bearer t');
    assert.ok(!('authorization' in authHeaders('')));
  });

  it('lists skills against the stub', async () => {
    const data = await listSkills({ token: 't' });
    assert.deepEqual(data.items, [{ tag: 'a/b' }]);
    assert.equal(data.next_cursor, null);
  });

  it('maps contract errors to code + message', async () => {
    await assert.rejects(api('/v1/taken', { token: 't' }), (err) => {
      assert.equal(err.code, 'tag-taken');
      assert.equal(err.status, 409);
      return true;
    });
  });

  it('returns null on 204', async () => {
    assert.equal(await api('/v1/empty', { token: 't' }), null);
  });

  it('ships labeled demo data', () => {
    assert.ok(DEMO_SKILLS.items.length >= 1);
    assert.match(DEMO_NOTICE, /demo data/i);
  });
});
