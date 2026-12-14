import { ButtonLink, Card, Badge, Code, CodeBlock } from '../components/ui.jsx';
import { SITE } from '../lib/site.js';

const FEATURES = [
  {
    title: 'Registry, not copies',
    body: 'Skills live in one versioned registry. Agents fetch the latest on demand instead of vendoring stale snapshots.',
  },
  {
    title: 'Diff-only regeneration',
    body: 'Push to a linked repo and only what changed is re-scanned. Identical commits reuse the published skill.',
  },
  {
    title: 'Tiny stubs',
    body: 'Installed skills are pointers: a stable description plus live URLs. Routing never churns across versions.',
  },
  {
    title: 'Version-pinned reads',
    body: 'Every reference resolves to an immutable v:N URL, so a mid-read publish can never mix versions.',
  },
  {
    title: 'Private by default when needed',
    body: 'Bearer tokens with per-tag grants gate private skills on the API and delivery alike.',
  },
  {
    title: 'MCP-native',
    body: 'list_skills, get_manifest, read_file, and fetch_bundle_url over Streamable HTTP for any agent host.',
  },
];

const STEPS = [
  { n: '1', title: 'Point at code', body: 'Submit a repo or upload a directory from the CLI or dashboard.' },
  { n: '2', title: 'Sandbox generates', body: 'One isolated machine per job runs the agent and publishes the skill.' },
  { n: '3', title: 'Agents fetch live', body: 'Install the stub once; every read resolves to the current version.' },
];

export default function Home() {
  return (
    <div>
      <section className="py-16 text-center sm:py-24">
        <Badge variant="accent" className="mb-6">skillgen</Badge>
        <h1 className="mx-auto max-w-3xl text-4xl font-bold tracking-tight sm:text-6xl">
          Read a codebase once, <span className="text-[var(--primary)]">turn it into agent skills.</span>
        </h1>
        <p className="mx-auto mt-6 max-w-2xl text-lg text-[var(--muted)]">{SITE.description}</p>
        <div className="mt-8 flex flex-wrap justify-center gap-3">
          <ButtonLink href="/docs/getting-started">Get started</ButtonLink>
          <ButtonLink href="/dashboard" variant="secondary">Open dashboard</ButtonLink>
          <ButtonLink href="/docs" variant="ghost">Read the docs</ButtonLink>
        </div>
        <div className="mx-auto mt-10 max-w-xl text-left">
          <CodeBlock>$ hstack add meta/react{'\n'}# stub installed — your agent fetches the live skill itself</CodeBlock>
        </div>
      </section>

      <section className="py-8">
        <h2 className="text-center text-2xl font-bold tracking-tight">How it works</h2>
        <div className="mt-6 grid gap-4 sm:grid-cols-3">
          {STEPS.map((s) => (
            <Card key={s.n}>
              <div className="flex h-9 w-9 items-center justify-center rounded-full bg-[var(--primary)] font-mono text-sm font-bold text-[var(--primary-ink)]">
                {s.n}
              </div>
              <h3 className="mt-3 text-lg font-bold">{s.title}</h3>
              <p className="mt-1 text-sm text-[var(--muted)]">{s.body}</p>
            </Card>
          ))}
        </div>
      </section>

      <section className="py-8">
        <h2 className="text-center text-2xl font-bold tracking-tight">Why teams use skillgen</h2>
        <div className="mt-6 grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
          {FEATURES.map((f) => (
            <Card key={f.title}>
              <h3 className="text-base font-bold">{f.title}</h3>
              <p className="mt-1 text-sm text-[var(--muted)]">{f.body}</p>
            </Card>
          ))}
        </div>
      </section>

      <section className="py-8">
        <Card className="bg-[var(--surface-2)]">
          <div className="flex flex-col items-start justify-between gap-4 sm:flex-row sm:items-center">
            <div>
              <h2 className="text-xl font-bold">A stub is all you install</h2>
              <p className="mt-1 text-sm text-[var(--muted)]">
                Stable description, live URLs. Fetch <Code>SKILL.md</Code>, check the{' '}
                <Code>manifest.json</Code>, or grab <Code>skill.tgz</Code> in one request.
              </p>
            </div>
            <ButtonLink href="/docs/stubs" variant="secondary">How stubs work</ButtonLink>
          </div>
        </Card>
      </section>
    </div>
  );
}
