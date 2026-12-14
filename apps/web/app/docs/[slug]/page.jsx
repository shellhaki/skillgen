import Link from 'next/link';
import { notFound } from 'next/navigation';
import { Notice } from '../../../components/ui.jsx';
import { getNav, getPage } from '../../../lib/docs.js';

export function generateStaticParams() {
  return getNav().map((p) => ({ slug: p.slug }));
}

export function generateMetadata({ params }) {
  const page = getPage(params.slug);
  return { title: page ? page.title : 'Not found' };
}

export default function DocPage({ params }) {
  const page = getPage(params.slug);
  if (!page) notFound();
  const nav = getNav();
  const idx = nav.findIndex((p) => p.slug === params.slug);
  const prev = idx > 0 ? nav[idx - 1] : null;
  const next = idx >= 0 && idx < nav.length - 1 ? nav[idx + 1] : null;
  return (
    <div className="flex flex-col gap-8 py-10 lg:flex-row">
      <aside className="w-full shrink-0 lg:w-60">
        <nav className="flex flex-row gap-1 overflow-x-auto lg:sticky lg:top-20 lg:flex-col">
          {nav.map((p) => (
            <Link
              key={p.slug}
              href={`/docs/${p.slug}`}
              className={`whitespace-nowrap rounded-[var(--radius-md)] px-3 py-2 text-sm font-medium ${
                p.slug === params.slug
                  ? 'bg-[var(--primary-soft)] text-[var(--primary)]'
                  : 'text-[var(--muted)] hover:bg-[var(--surface-2)] hover:text-[var(--foreground)]'
              }`}
            >
              {p.title}
            </Link>
          ))}
        </nav>
      </aside>
      <article className="min-w-0 flex-1">
        {page.sample && (
          <div className="mb-4">
            <Notice tone="warning">Sample fallback page — the docs source was unavailable at build time.</Notice>
          </div>
        )}
        <div className="prose-sg" dangerouslySetInnerHTML={{ __html: page.html }} />
        <div className="mt-10 flex justify-between gap-4 border-t border-[var(--soft-border)] pt-6">
          <div>{prev && <Link href={`/docs/${prev.slug}`} className="text-sm font-semibold text-[var(--primary)]">← {prev.title}</Link>}</div>
          <div>{next && <Link href={`/docs/${next.slug}`} className="text-sm font-semibold text-[var(--primary)]">{next.title} →</Link>}</div>
        </div>
      </article>
    </div>
  );
}
