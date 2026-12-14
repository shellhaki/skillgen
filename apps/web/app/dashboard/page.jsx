'use client';
import Link from 'next/link';
import { useEffect, useState } from 'react';
import { Card, Button, ButtonLink, Input, Badge, Notice, Code } from '../../components/ui.jsx';
import { listSkills, DEMO_SKILLS, DEMO_NOTICE } from '../../lib/registry.js';
import { registryBase } from '../../lib/site.js';
import { useToken } from '../../lib/use-token.js';

export default function Dashboard() {
  const [token] = useToken();
  const [query, setQuery] = useState('');
  const [skills, setSkills] = useState(null);
  const [demo, setDemo] = useState(false);
  const [error, setError] = useState('');
  const [loading, setLoading] = useState(true);

  async function load(q) {
    setLoading(true);
    setError('');
    try {
      const data = await listSkills({ q, token });
      setSkills(data);
      setDemo(false);
    } catch (err) {
      // Reads are public; a network failure means the registry is down —
      // show labeled demo data instead of a blank page.
      setSkills(DEMO_SKILLS);
      setDemo(true);
      setError(err.code ? `${err.code}: ${err.message}` : String(err));
    } finally {
      setLoading(false);
    }
  }

  useEffect(() => {
    load('');
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  return (
    <div className="py-10">
      <div className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <h1 className="text-3xl font-bold tracking-tight">Dashboard</h1>
          <p className="mt-1 text-sm text-[var(--muted)]">
            Registry: <Code>{registryBase()}</Code> · public browsing needs no login
          </p>
        </div>
        <div className="flex gap-2">
          <ButtonLink href="/dashboard/submit">Generate a skill</ButtonLink>
          <ButtonLink href="/dashboard/tokens" variant="secondary">
            {token ? 'Token saved ✓' : 'Set token'}
          </ButtonLink>
        </div>
      </div>

      {demo && (
        <div className="mt-4">
          <Notice tone="warning">{DEMO_NOTICE}</Notice>
        </div>
      )}

      <form
        className="mt-6 flex gap-2"
        onSubmit={(e) => {
          e.preventDefault();
          load(query);
        }}
      >
        <Input
          placeholder="Search skills, e.g. meta/react"
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          aria-label="Search skills"
        />
        <Button type="submit" variant="secondary">Search</Button>
        <ButtonLink href="/dashboard/jobs" variant="ghost">Jobs →</ButtonLink>
      </form>

      <div className="mt-4">
        {loading && <p className="text-sm text-[var(--muted)]">Loading skills…</p>}
        {!loading && skills && (
          <div className="grid gap-4 sm:grid-cols-2">
            {skills.items.map((s) => (
              <Link key={s.tag} href={`/dashboard/skill?tag=${encodeURIComponent(s.tag)}`}>
                <Card className="h-full transition-colors hover:border-[var(--primary)]">
                  <div className="flex items-center justify-between gap-2">
                    <h2 className="font-mono text-base font-bold">{s.tag}</h2>
                    {s.visibility === 'private' ? (
                      <Badge variant="warning">private</Badge>
                    ) : (
                      <Badge>public</Badge>
                    )}
                  </div>
                  <p className="mt-2 text-sm text-[var(--muted)]">
                    {s.latest ? (
                      <>v{s.latest.version} · <Code>{String(s.latest.source_commit).slice(0, 12)}</Code></>
                    ) : (
                      'no versions yet'
                    )}
                  </p>
                  {demo && (
                    <p className="mt-1 text-xs text-[var(--faint)]">demo data</p>
                  )}
                </Card>
              </Link>
            ))}
          </div>
        )}
        {!loading && skills && skills.items.length === 0 && (
          <p className="text-sm text-[var(--muted)]">No skills found.</p>
        )}
        {error && !demo && (
          <div className="mt-4">
            <Notice tone="danger">{error}</Notice>
          </div>
        )}
      </div>
    </div>
  );
}
