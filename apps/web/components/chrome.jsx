import Link from 'next/link';
import { NAV } from '../lib/site.js';

// Brand usage (brand/USAGE.md): full-color lockup on light, mono mark in
// white on dark via currentColor. Minimum lockup width 96px.
export function Logo({ compact = false }) {
  return (
    <Link href="/" className="flex items-center gap-2" aria-label="skillgen home">
      <img
        src="/brand/svg/lockup-horizontal.svg"
        alt="skillgen"
        width={compact ? 120 : 148}
        height={compact ? 26 : 32}
        className="block dark:hidden"
      />
      <span className="hidden dark:flex items-center gap-2 text-white">
        <img src="/brand/svg/mark-mono.svg" alt="" width={28} height={28} className="text-white" />
        <span className="text-lg font-bold tracking-tight">skillgen</span>
      </span>
    </Link>
  );
}

export function Header() {
  return (
    <header className="sticky top-0 z-10 border-b border-[var(--soft-border)] bg-[var(--background)]/90 backdrop-blur">
      <div className="mx-auto flex h-16 max-w-6xl items-center justify-between px-4">
        <Logo />
        <nav className="flex items-center gap-1">
          {NAV.map((item) => (
            <Link
              key={item.href}
              href={item.href}
              className="rounded-[var(--radius-md)] px-3 py-2 text-sm font-semibold text-[var(--muted)] hover:bg-[var(--surface-2)] hover:text-[var(--foreground)]"
            >
              {item.label}
            </Link>
          ))}
          <Link
            href="/dashboard/submit"
            className="ml-2 rounded-[var(--radius-md)] bg-[var(--primary)] px-4 py-2 text-sm font-semibold text-[var(--primary-ink)] hover:bg-[var(--primary-hover)]"
          >
            Generate a skill
          </Link>
        </nav>
      </div>
    </header>
  );
}

export function Footer() {
  return (
    <footer className="mt-16 border-t border-[var(--soft-border)]">
      <div className="mx-auto flex max-w-6xl flex-col gap-4 px-4 py-8 text-sm text-[var(--muted)] sm:flex-row sm:items-center sm:justify-between">
        <div className="flex items-center gap-3">
          <img src="/brand/svg/mark-flat.svg" alt="" width={24} height={24} />
          <span>
            <strong className="text-[var(--foreground)]">skillgen</strong> — read a codebase once, turn it into
            agent skills.
          </span>
        </div>
        <div className="flex gap-4">
          <Link href="/docs" className="hover:text-[var(--foreground)]">Docs</Link>
          <Link href="/dashboard" className="hover:text-[var(--foreground)]">Dashboard</Link>
          <Link href="/docs/troubleshooting" className="hover:text-[var(--foreground)]">Support</Link>
        </div>
      </div>
    </footer>
  );
}
