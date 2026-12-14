'use client';
import Link from 'next/link';
import { useState } from 'react';
import { Card, Button, Input, Label, Notice, Code, CodeBlock } from '../../../components/ui.jsx';
import { useToken } from '../../../lib/use-token.js';

export default function TokensPage() {
  const [token, setToken] = useToken();
  const [draft, setDraft] = useState('');
  const [saved, setSaved] = useState(false);

  return (
    <div className="py-10">
      <Link href="/dashboard" className="text-sm font-semibold text-[var(--primary)]">← Dashboard</Link>
      <h1 className="mt-2 text-3xl font-bold tracking-tight">Token setup</h1>
      <p className="mt-1 max-w-2xl text-sm text-[var(--muted)]">
        Public reads need no auth. Every write — submitting jobs, reserving tags — sends your token as{' '}
        <Code>Authorization: Bearer &lt;token&gt;</Code>. The dashboard stores it only in this browser.
      </p>
      <Card className="mt-4 max-w-2xl">
        <Label>Paste a user token</Label>
        <div className="flex gap-2">
          <Input
            type="password"
            placeholder="sg_…"
            value={draft}
            onChange={(e) => {
              setDraft(e.target.value);
              setSaved(false);
            }}
            className="font-mono"
          />
          <Button
            variant="secondary"
            onClick={() => {
              setToken(draft.trim());
              setDraft('');
              setSaved(true);
            }}
            disabled={!draft.trim()}
          >
            Save
          </Button>
          {token && (
            <Button variant="ghost" onClick={() => { setToken(''); setSaved(false); }}>
              Clear
            </Button>
          )}
        </div>
        <p className="mt-2 text-sm text-[var(--muted)]">
          Status: {token ? 'a token is saved for this browser.' : 'no token saved.'}
          {saved && ' Saved ✓'}
        </p>
        <div className="mt-3">
          <Notice tone="warning">Treat tokens like passwords. Never paste one into a public skill or screenshot.</Notice>
        </div>
      </Card>
      <Card className="mt-4 max-w-2xl">
        <h2 className="text-lg font-bold">Local development</h2>
        <p className="mt-1 text-sm text-[var(--muted)]">
          The local registry dev server accepts <Code>dev-admin-token</Code> unless overridden (see{' '}
          <Code>registry/README.md</Code>). Same header shape everywhere:
        </p>
        <div className="mt-3">
          <CodeBlock>{`curl -H "Authorization: Bearer dev-admin-token" \\
  -H "content-type: application/json" \\
  -d '{"source":{"type":"github-public","repo":"meta/react"}}' \\
  http://127.0.0.1:18714/v1/jobs`}</CodeBlock>
        </div>
      </Card>
    </div>
  );
}
