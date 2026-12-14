'use client';
import Link from 'next/link';
import { Suspense, useEffect, useState } from 'react';
import { useSearchParams } from 'next/navigation';
import { Card, Button, Badge, Notice, Code } from '../../../components/ui.jsx';
import { getSkill, reserveTag } from '../../../lib/registry.js';
import { deliveryBase } from '../../../lib/site.js';
import { useToken } from '../../../lib/use-token.js';

function SkillDetail() {
  const params = useSearchParams();
  const tag = params.get('tag') ?? '';
  const [token] = useToken();
  const [skill, setSkill] = useState(null);
  const [error, setError] = useState('');
  const [action, setAction] = useState('');

  useEffect(() => {
    if (!tag) return;
    getSkill(tag, { token })
      .then((data) => {
        setSkill(data);
        setError('');
      })
      .catch((err) => setError(err.code ? `${err.code}: ${err.message}` : String(err)));
  }, [tag, token]);

  async function onReserve() {
    setAction('');
    try {
      await reserveTag(tag, { token });
      setAction(`Tag ${tag} reserved.`);
    } catch (err) {
      setAction(err.code ? `${err.code}: ${err.message}` : String(err));
    }
  }

  if (!tag) return <Notice tone="warning">Missing ?tag= parameter.</Notice>;

  return (
    <div>
      <Link href="/dashboard" className="text-sm font-semibold text-[var(--primary)]">← All skills</Link>
      <h1 className="mt-2 font-mono text-3xl font-bold tracking-tight">{tag}</h1>
      {error && (
        <div className="mt-4">
          <Notice tone="danger">{error}</Notice>
        </div>
      )}
      {skill && (
        <div className="mt-4 grid gap-4">
          <Card>
            <div className="flex flex-wrap items-center gap-2">
              <Badge>{skill.visibility ?? 'public'}</Badge>
              {skill.repo && <span className="text-sm text-[var(--muted)]">repo: <Code>{skill.repo}</Code></span>}
            </div>
            <h2 className="mt-4 text-lg font-bold">Latest files</h2>
            <ul className="mt-2 space-y-1 font-mono text-sm">
              {['SKILL.md', 'manifest.json', 'skill.tgz'].map((path) => (
                <li key={path}>
                  <a
                    className="text-[var(--primary)] underline"
                    href={`${deliveryBase()}/s/${tag}/latest/${path}`}
                  >
                    /s/{tag}/latest/{path}
                  </a>
                </li>
              ))}
            </ul>
            <h2 className="mt-4 text-lg font-bold">Versions</h2>
            {skill.versions && skill.versions.length > 0 ? (
              <ul className="mt-2 space-y-1 text-sm">
                {skill.versions.map((v) => (
                  <li key={v.version} className="flex flex-wrap items-center gap-2">
                    <Badge variant="info">v{v.version}</Badge>
                    {v.source_commit && <Code>{String(v.source_commit).slice(0, 12)}</Code>}
                    {v.created_at && <span className="text-[var(--muted)]">{v.created_at}</span>}
                  </li>
                ))}
              </ul>
            ) : (
              <p className="mt-2 text-sm text-[var(--muted)]">No versions published yet.</p>
            )}
          </Card>
          <Card>
            <h2 className="text-lg font-bold">Reserve this tag</h2>
            <p className="mt-1 text-sm text-[var(--muted)]">
              First publish reserves a tag; collisions return <Code>409 tag-taken</Code>. Writes need a token.
            </p>
            <div className="mt-3 flex items-center gap-2">
              <Button onClick={onReserve} disabled={!token}>Reserve tag</Button>
              {!token && (
                <Link href="/dashboard/tokens" className="text-sm font-semibold text-[var(--primary)]">
                  Set a token first →
                </Link>
              )}
            </div>
            {action && <p className="mt-2 font-mono text-sm">{action}</p>}
          </Card>
        </div>
      )}
    </div>
  );
}

export default function SkillPage() {
  return (
    <div className="py-10">
      <Suspense fallback={<p className="text-sm text-[var(--muted)]">Loading…</p>}>
        <SkillDetail />
      </Suspense>
    </div>
  );
}
