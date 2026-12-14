'use client';
import Link from 'next/link';
import { useState } from 'react';
import { Card, Button, Input, Label, Notice, Code } from '../../../components/ui.jsx';
import { submitJob } from '../../../lib/registry.js';
import { useToken } from '../../../lib/use-token.js';

export default function SubmitPage() {
  const [token] = useToken();
  const [repo, setRepo] = useState('');
  const [ref, setRef] = useState('');
  const [tag, setTag] = useState('');
  const [baseVersion, setBaseVersion] = useState('');
  const [result, setResult] = useState(null);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);

  async function onSubmit(e) {
    e.preventDefault();
    setError('');
    setResult(null);
    setBusy(true);
    try {
      const source = { type: 'github-public', repo: repo.trim().toLowerCase(), ref: ref.trim() || undefined };
      const data = await submitJob(source, {
        token,
        tag: tag.trim().toLowerCase() || undefined,
        baseVersion: baseVersion ? Number(baseVersion) : undefined,
      });
      setResult(data);
    } catch (err) {
      setError(err.code ? `${err.code}: ${err.message}` : String(err));
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="py-10">
      <Link href="/dashboard" className="text-sm font-semibold text-[var(--primary)]">← Dashboard</Link>
      <h1 className="mt-2 text-3xl font-bold tracking-tight">Generate a skill</h1>
      <p className="mt-1 text-sm text-[var(--muted)]">
        Submits <Code>POST /v1/jobs</Code>. Writes need a token; uploads (500 files / 2 MiB) go through the CLI.
      </p>
      {!token && (
        <div className="mt-4">
          <Notice tone="warning">
            No token set — submitting will fail with 401. <Link href="/dashboard/tokens" className="font-semibold underline">Set a token first.</Link>
          </Notice>
        </div>
      )}
      <Card className="mt-4 max-w-2xl">
        <form onSubmit={onSubmit} className="grid gap-4">
          <div>
            <Label>Repository (owner/repo, public)</Label>
            <Input placeholder="meta/react" value={repo} onChange={(e) => setRepo(e.target.value)} required />
          </div>
          <div>
            <Label>Ref (commit SHA; empty = default branch)</Label>
            <Input placeholder="abc123…" value={ref} onChange={(e) => setRef(e.target.value)} className="font-mono" />
          </div>
          <div className="grid gap-4 sm:grid-cols-2">
            <div>
              <Label>Tag (optional)</Label>
              <Input placeholder="meta/react" value={tag} onChange={(e) => setTag(e.target.value)} className="font-mono" />
            </div>
            <div>
              <Label>Base version (updates only)</Label>
              <Input placeholder="e.g. 12" inputMode="numeric" value={baseVersion} onChange={(e) => setBaseVersion(e.target.value)} className="font-mono" />
            </div>
          </div>
          <div>
            <Button type="submit" disabled={busy || !token}>{busy ? 'Submitting…' : 'Submit job'}</Button>
          </div>
        </form>
      </Card>
      {error && (
        <div className="mt-4 max-w-2xl">
          <Notice tone="danger">{error}</Notice>
        </div>
      )}
      {result && (
        <div className="mt-4 max-w-2xl">
          <Notice tone="info">
            Job <Code>{result.job_id}</Code> queued.{' '}
            <Link href={`/dashboard/job?id=${encodeURIComponent(result.job_id)}`} className="font-semibold underline">
              Follow its status →
            </Link>
          </Notice>
        </div>
      )}
    </div>
  );
}
