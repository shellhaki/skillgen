// shadcn-style UI primitives (no runtime deps): Button, Card, Input, Badge,
// Code, Notice. Classnames follow the shadcn variant spirit; theme comes
// from styles/tokens.css custom properties.
import Link from 'next/link';

const buttonVariants = {
  primary: 'bg-[var(--primary)] text-[var(--primary-ink)] hover:bg-[var(--primary-hover)]',
  secondary: 'bg-[var(--surface-2)] text-[var(--foreground)] border border-[var(--border)] hover:border-[var(--faint)]',
  ghost: 'text-[var(--muted)] hover:text-[var(--foreground)] hover:bg-[var(--surface-2)]',
  danger: 'bg-[var(--danger)] text-white hover:opacity-90',
};

export function Button({ variant = 'primary', className = '', ...props }) {
  return (
    <button
      className={`inline-flex items-center justify-center gap-2 rounded-[var(--radius-md)] px-4 py-2 text-sm font-semibold transition-colors disabled:opacity-50 disabled:cursor-not-allowed ${buttonVariants[variant] ?? buttonVariants.primary} ${className}`}
      {...props}
    />
  );
}

export function ButtonLink({ href, variant = 'primary', className = '', children }) {
  return (
    <Link
      href={href}
      className={`inline-flex items-center justify-center gap-2 rounded-[var(--radius-md)] px-4 py-2 text-sm font-semibold transition-colors ${buttonVariants[variant] ?? buttonVariants.primary} ${className}`}
    >
      {children}
    </Link>
  );
}

export function Card({ className = '', ...props }) {
  return (
    <div
      className={`rounded-[var(--radius-lg)] border border-[var(--border)] bg-[var(--surface)] p-5 ${className}`}
      {...props}
    />
  );
}

export function Input({ className = '', ...props }) {
  return (
    <input
      className={`w-full rounded-[var(--radius-md)] border border-[var(--border)] bg-[var(--surface)] px-3 py-2 text-sm text-[var(--foreground)] placeholder:text-[var(--faint)] focus:outline-none focus:ring-2 focus:ring-[var(--primary)] ${className}`}
      {...props}
    />
  );
}

export function Textarea({ className = '', ...props }) {
  return (
    <textarea
      className={`w-full rounded-[var(--radius-md)] border border-[var(--border)] bg-[var(--surface)] px-3 py-2 text-sm text-[var(--foreground)] placeholder:text-[var(--faint)] focus:outline-none focus:ring-2 focus:ring-[var(--primary)] ${className}`}
      {...props}
    />
  );
}

export function Label({ children }) {
  return <label className="mb-1 block text-sm font-semibold text-[var(--foreground)]">{children}</label>;
}

const badgeVariants = {
  default: 'bg-[var(--surface-2)] text-[var(--muted)] border-[var(--border)]',
  success: 'bg-[var(--primary-soft)] text-[var(--ember-700)] border-[var(--ember-200)]',
  info: 'bg-[var(--primary-soft)] text-[var(--primary)] border-[var(--ember-200)]',
  warning: 'bg-[#fdf3e3] text-[var(--warning)] border-[#f0dfb8]',
  danger: 'bg-[#fdecec] text-[var(--danger)] border-[#f5c6c6]',
  accent: 'bg-[var(--primary)] text-[var(--primary-ink)] border-transparent',
};

export function Badge({ variant = 'default', className = '', ...props }) {
  return (
    <span
      className={`inline-flex items-center rounded-full border px-2.5 py-0.5 text-xs font-semibold ${badgeVariants[variant] ?? badgeVariants.default} ${className}`}
      {...props}
    />
  );
}

export function Code({ className = '', ...props }) {
  return (
    <code
      className={`rounded-[var(--radius-sm)] border border-[var(--soft-border)] bg-[var(--surface-2)] px-1.5 py-0.5 font-mono text-[0.85em] ${className}`}
      {...props}
    />
  );
}

export function Notice({ tone = 'info', children }) {
  const tones = {
    info: 'border-[var(--ember-200)] bg-[var(--primary-soft)] text-[var(--ink-900)]',
    warning: 'border-[#f0dfb8] bg-[#fdf6e8] text-[var(--ink-900)]',
    danger: 'border-[#f5c6c6] bg-[#fdecec] text-[var(--ink-900)]',
  };
  return (
    <div className={`rounded-[var(--radius-md)] border px-4 py-3 text-sm ${tones[tone] ?? tones.info}`}>
      {children}
    </div>
  );
}

export function CodeBlock({ children }) {
  return (
    <pre className="overflow-x-auto rounded-[var(--radius-md)] bg-[var(--ink-950)] p-4 font-mono text-sm text-[#f2f4f8]">
      {children}
    </pre>
  );
}
