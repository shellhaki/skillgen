import Link from 'next/link';
import { Card, Badge, Notice } from '../../components/ui.jsx';
import { getNav, isSampleBuild } from '../../lib/docs.js';

export const metadata = { title: 'Docs' };

export default function DocsIndex() {
  const nav = getNav();
  const sample = isSampleBuild();
  return (
    <div className="py-10">
      <h1 className="text-3xl font-bold tracking-tight">Docs</h1>
      <p className="mt-2 text-[var(--muted)]">
        Concepts, guides, and reference. Rendered from <code>docs/</code> at build time.
      </p>
      {sample && (
        <div className="mt-4">
          <Notice tone="warning">
            Sample fallback: the docs source was unavailable at build time, so this index shows sample pages.
          </Notice>
        </div>
      )}
      <div className="mt-6 grid gap-4 sm:grid-cols-2">
        {nav.map((p) => (
          <Link key={p.slug} href={`/docs/${p.slug}`}>
            <Card className="h-full transition-colors hover:border-[var(--primary)]">
              <div className="flex items-center justify-between gap-2">
                <h2 className="text-lg font-bold">{p.title}</h2>
                {sample && <Badge variant="warning">sample</Badge>}
              </div>
              <p className="mt-1 font-mono text-xs text-[var(--faint)]">/docs/{p.slug}</p>
            </Card>
          </Link>
        ))}
      </div>
    </div>
  );
}
