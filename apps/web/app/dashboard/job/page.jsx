'use client';
import Link from 'next/link';
import { Suspense, useEffect, useState } from 'react';
import { useSearchParams } from 'next/navigation';
import { Card, Badge, Notice, Code } from '../../../components/ui.jsx';
import { getJob, DEMO_JOB } from '../../../lib/registry.js';
import { useToken, statusVariant } from '../../../lib/use-token.js';

const LIFECYCLE = ['queued', 'claimed', 'provisioning', 'scanning', 'generating', 'publishing', 'done'];

function JobDetail() {
  const params = useSearchParams();
  const id = params.get('id') ?? '';
  const [token] = useToken();
  const [job, setJob] = useState(null);
  const [error, setError] = useState('');
  const [demo, setDemo] = useState(false);

  useEffect(() => {
    if (!id) return;
    let timer;
    async function poll() {
      try {
        const data = await getJob(id, { token });
        setJob(data);
        setDemo(false);
        setError('');
        if (data.status !== 'done' && data.status !== 'failed') {
          timer = setTimeout(poll, 5000);
        }
      } catch (err) {
        if (id === DEMO_JOB.job_id) {
          setJob(DEMO_JOB);
          setDemo(true);
        } else {
          setError(err.code ? `${err.code}: ${err.message}` : String(err));
        }
      }
    }
    poll();
    return () => clearTimeout(timer);
  }, [id, token]);

  if (!id) return <Notice tone="warning">Missing ?id= parameter.</Notice>;

  return (
    <div>
      <Link href="/dashboard/jobs" className="text-sm font-semibold text-[var(--primary)]">← All jobs</Link>
      <h1 className="mt-2 font-mono text-2xl font-bold tracking-tight">{id}</h1>
      {demo && (
        <div className="mt-4">
          <Notice tone="warning">Demo job — the registry is unreachable.</Notice>
        </div>
      )}
      {error && (
        <div className="mt-4">
          <Notice tone="danger">{error}</Notice>
        </div>
      )}
      {job && (
        <div className="mt-4 grid gap-4">
          <Card>
            <div className="flex flex-wrap items-center gap-3">
              <Badge variant={statusVariant(job.status)}>{job.status}</Badge>
              {job.tag && (
                <Link href={`/dashboard/skill?tag=${encodeURIComponent(job.tag)}`} className="font-mono text-sm text-[var(--primary)] underline">
                  {job.tag}
                </Link>
              )}
              {job.version != null && <span className="text-sm text-[var(--muted)]">v{job.version}</span>}
            </div>
            <ol className="mt-4 flex flex-wrap gap-1">
              {LIFECYCLE.map((phase) => {
                const reached =
                  LIFECYCLE.indexOf(job.status) >= 0 && LIFECYCLE.indexOf(phase) <= LIFECYCLE.indexOf(job.status);
                return (
                  <li
                    key={phase}
                    className={`rounded-full px-2.5 py-1 font-mono text-xs ${
                      reached ? 'bg-[var(--primary)] text-[var(--primary-ink)]' : 'bg-[var(--surface-2)] text-[var(--faint)]'
                    }`}
                  >
                    {phase}
                  </li>
                );
              })}
              {job.status === 'failed' && <li className="rounded-full bg-[var(--danger)] px-2.5 py-1 font-mono text-xs text-white">failed</li>}
            </ol>
            {job.error && (
              <p className="mt-3 font-mono text-sm text-[var(--danger)]">{job.error}</p>
            )}
            {job.manifest && (
              <details className="mt-3">
                <summary className="cursor-pointer text-sm font-semibold">Manifest</summary>
                <pre className="mt-2 overflow-x-auto rounded-[var(--radius-md)] bg-[var(--ink-950)] p-4 font-mono text-xs text-[#f2f4f8]">
                  {JSON.stringify(job.manifest, null, 2)}
                </pre>
              </details>
            )}
            {job.status !== 'done' && job.status !== 'failed' && !demo && (
              <p className="mt-3 text-sm text-[var(--muted)]">
                Polling every 5s… status: <Code>{job.status}</Code>
              </p>
            )}
          </Card>
        </div>
      )}
    </div>
  );
}

export default function JobPage() {
  return (
    <div className="py-10">
      <Suspense fallback={<p className="text-sm text-[var(--muted)]">Loading…</p>}>
        <JobDetail />
      </Suspense>
    </div>
  );
}
