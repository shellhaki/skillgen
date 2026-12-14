// Minimal registry API client for the dashboard. Shapes follow
// contracts/API.md: JSON everywhere, errors as {error: {code, message}},
// paged lists as {items, next_cursor}.
import { registryBase } from './site.js';

export class RegistryError extends Error {
  constructor(code, message, status) {
    super(message || code);
    this.code = code;
    this.status = status;
  }
}

export function authHeaders(token) {
  const headers = { accept: 'application/json' };
  if (token) headers.authorization = `Bearer ${token}`;
  return headers;
}

export async function api(path, { token, method = 'GET', body } = {}) {
  const res = await fetch(registryBase() + path, {
    method,
    headers: {
      ...authHeaders(token),
      ...(body ? { 'content-type': 'application/json' } : {}),
    },
    body: body ? JSON.stringify(body) : undefined,
  });
  if (res.status === 204) return null;
  let data = null;
  try {
    data = await res.json();
  } catch {
    throw new RegistryError('bad-response', `Registry returned HTTP ${res.status}`, res.status);
  }
  if (!res.ok) {
    const code = data?.error?.code ?? 'request-failed';
    const message = data?.error?.message ?? `Registry returned HTTP ${res.status}`;
    throw new RegistryError(code, message, res.status);
  }
  return data;
}

export const listSkills = (opts = {}) => {
  const q = new URLSearchParams();
  if (opts.q) q.set('q', opts.q);
  if (opts.cursor) q.set('cursor', opts.cursor);
  const suffix = q.toString() ? `?${q}` : '';
  return api(`/v1/skills${suffix}`, opts);
};

export const getSkill = (tag, opts = {}) => api(`/v1/skills/${encodeURIComponent(tag)}`, opts);

export const reserveTag = (tag, opts = {}) =>
  api(`/v1/skills/${encodeURIComponent(tag)}/reserve`, { ...opts, method: 'POST', body: {} });

export const submitJob = (source, opts = {}) =>
  api('/v1/jobs', {
    ...opts,
    method: 'POST',
    body: { source, tag: opts.tag, base_version: opts.baseVersion },
  });

export const getJob = (id, opts = {}) => api(`/v1/jobs/${encodeURIComponent(id)}`, opts);

export const listJobs = (opts = {}) => {
  const q = new URLSearchParams();
  if (opts.tag) q.set('tag', opts.tag);
  if (opts.status) q.set('status', opts.status);
  if (opts.cursor) q.set('cursor', opts.cursor);
  const suffix = q.toString() ? `?${q}` : '';
  return api(`/v1/jobs${suffix}`, opts);
};

// Demo content shown only when the registry is unreachable, clearly labeled.
export const DEMO_NOTICE =
  'Registry unreachable — showing demo data. Start the local registry (registry/README.md) or set NEXT_PUBLIC_REGISTRY_URL.';

export const DEMO_SKILLS = {
  items: [
    {
      tag: 'meta/react',
      visibility: 'public',
      latest: { version: 12, source_commit: 'demo0001', created_at: '2026-12-01T00:00:00Z' },
    },
    {
      tag: 'local/demo',
      visibility: 'public',
      latest: { version: 1, source_commit: 'demo0002', created_at: '2026-12-02T00:00:00Z' },
    },
  ],
  next_cursor: null,
};

export const DEMO_JOB = {
  job_id: 'demo-job-1',
  status: 'done',
  tag: 'meta/react',
  version: 12,
};
