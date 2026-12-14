'use client';
import Link from 'next/link';
import { Suspense, useEffect, useState } from 'react';
import { useSearchParams } from 'next/navigation';
import { Card, Badge, Notice, Code, Input, Button } from '../../../components/ui.jsx';
import { listJobs } from '../../../lib/registry.js';
import { useToken, statusVariant } from '../../../lib/use-token.js';

function JobsList() {
  const params = useSearchParams();
  const [token] = useToken();
  const [tag, setTag] = useState(params.get('tag') ?? '');
  const [status, setStatus] = useState(params.get('status') ?? '');
  const [jobs, setJobs] = useState(null);
  const [error, setError] = useState('');
  const [loading, setLoading] = useState(true);

  async function load(t, s, cursor) {
    setLoading(true);
    setError('');
    try {
      const data = await listJobs({ tag: t || undefined, status: s || undefined, cursor, token });
      setJobs(data);
    } catch (err) {
      setError(err.code ? `${err.code}: ${err.message}` : String(err));
    } finally {
      setLoading(false);
    }
  }

  useEffect(() => {
    load(tag, status);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  return (
    <div>
      <h1 className="text-3xl font-bold tracking-tight">Jobs</h1>
      <form
        className="mt-4 flex flex-wrap gap-2"
        onSubmit={(e) => {
          e.preventDefault();
          load(tag, status);
        }}
      >
        <Input placeholder="filter by tag" value={tag} onChange={(e) => setTag(e.target.value)} className="max-w-60" aria-label="Filter by tag" />
        <Input placeholder="filter by status" value={status} onChange={(e) => setStatus(e.target.value)} className="max-w-60" aria-label="Filter by status" />
        <Button type="submit" variant="secondary">Filter</Button>
      </form>
      {error && (
        <div className="mt-4">
          <Notice tone="danger">{error}</Notice>
        </div>
      )}
      <div className="mt-4">
        {loading && <p className="text-sm text-[var(--muted)]">Loading jobs…</p>}
        {!loading && jobs && jobs.items.length === 0 && (
          <p className="text-sm text-[var(--muted)]">No jobs match.</p>
        )}
        {!loading && jobs && (
          <div className="grid gap-3">
            {jobs.items.map((j) => (
              <Link key={j.job_id} href={`/dashboard/job?id=${encodeURIComponent(j.job_id)}`}>
                <Card className="transition-colors hover:border-[var(--primary)]">
                  <div className="flex flex-wrap items-center gap-3">
                    <Badge variant={statusVariant(j.status)}>{j.status}</Badge>
                    <span className="font-mono text-sm font-bold">{j.job_id}</span>
                    {j.tag && <Code>{j.tag}</Code>}
                    {j.version != null && <span className="text-sm text-[var(--muted)]">v{j.version}</span>}
                  </div>
                  {j.error && <p className="mt-2 font-mono text-xs text-[var(--danger)]">{j.error}</p>}
                </Card>
              </Link>
            ))}
          </div>
        )}
        {!loading && jobs?.next_cursor && (
          <div className="mt-4">
            <Button variant="secondary" onClick={() => load(tag, status, jobs.next_cursor)}>
              Next page
            </Button>
          </div>
        )}
      </div>
    </div>
  );
}

export default function JobsPage() {
  return (
    <div className="py-10">
      <Suspense fallback={<p className="text-sm text-[var(--muted)]">Loading…</p>}>
        <JobsList />
      </Suspense>
    </div>
  );
}
