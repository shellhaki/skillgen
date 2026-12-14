// In-memory Store + Bucket. Used by the test suite; doubles as the reference
// implementation of the Store contract (single-threaded, exact semantics).

import type { JobRow, JobStatus, SkillRow, TokenRow, VersionRow } from "../types.ts";
import type { Bucket, ObjectBody, Store } from "./store.ts";

export class MemoryStore implements Store {
  skills = new Map<string, SkillRow>();
  versions = new Map<string, VersionRow[]>(); // tag -> rows ascending by v
  jobs = new Map<string, JobRow>();
  tokens = new Map<string, TokenRow>(); // hash -> row
  grants = new Set<string>(); // `${tag}\0${userId}`

  async getSkill(tag: string): Promise<SkillRow | null> {
    return this.skills.get(tag) ?? null;
  }

  async reserveSkill(tag: string, owner: string, visibility: string, repo: string | null): Promise<boolean> {
    if (this.skills.has(tag)) return false;
    this.skills.set(tag, { tag, owner, visibility: visibility as SkillRow["visibility"], repo, created_at: now() });
    return true;
  }

  async listSkills(q: string): Promise<SkillRow[]> {
    const needle = q.trim().toLowerCase();
    return [...this.skills.values()].filter((s) => !needle || s.tag.includes(needle));
  }

  async skillsByRepo(repo: string): Promise<SkillRow[]> {
    return [...this.skills.values()].filter((s) => s.repo === repo);
  }

  async latestVersion(tag: string): Promise<VersionRow | null> {
    const rows = this.versions.get(tag);
    return rows && rows.length > 0 ? rows[rows.length - 1] : null;
  }

  async getVersion(tag: string, v: number): Promise<VersionRow | null> {
    return this.versions.get(tag)?.find((r) => r.v === v) ?? null;
  }

  async listVersions(tag: string): Promise<VersionRow[]> {
    return [...(this.versions.get(tag) ?? [])];
  }

  async insertVersion(row: VersionRow): Promise<void> {
    const rows = this.versions.get(row.tag) ?? [];
    rows.push(row);
    rows.sort((a, b) => a.v - b.v);
    this.versions.set(row.tag, rows);
  }

  async createJob(row: JobRow): Promise<void> {
    this.jobs.set(row.id, { ...row });
  }

  async getJob(id: string): Promise<JobRow | null> {
    return this.jobs.get(id) ?? null;
  }

  async listJobs(tag: string | null, status: string | null): Promise<JobRow[]> {
    return [...this.jobs.values()].filter(
      (j) => (!tag || j.tag === tag) && (!status || j.status === status),
    );
  }

  async claimNext(nowIso: string, leaseUntilIso: string): Promise<JobRow | null> {
    const candidates = [...this.jobs.values()]
      .filter(
        (j) =>
          j.status === "queued" ||
          (isActive(j.status) && j.lease_until !== null && j.lease_until <= nowIso),
      )
      .sort((a, b) => (a.created_at < b.created_at ? -1 : 1));
    const job = candidates[0] ?? null;
    if (!job) return null;
    job.status = "claimed";
    job.lease_until = leaseUntilIso;
    job.updated_at = nowIso;
    return { ...job };
  }

  async heartbeat(id: string, leaseUntilIso: string): Promise<boolean> {
    const job = this.jobs.get(id);
    if (!job || !isActive(job.status)) return false;
    job.lease_until = leaseUntilIso;
    job.updated_at = now();
    return true;
  }

  async setJobStatus(id: string, status: JobStatus, error?: string | null): Promise<boolean> {
    const job = this.jobs.get(id);
    if (!job) return false;
    job.status = status;
    job.updated_at = now();
    if (error !== undefined) job.error = error;
    return true;
  }

  async finishJob(id: string, tag: string): Promise<boolean> {
    const job = this.jobs.get(id);
    if (!job) return false;
    job.tag = tag;
    job.status = "done";
    job.lease_until = null;
    job.updated_at = now();
    return true;
  }

  async findTokenByHash(hash: string): Promise<TokenRow | null> {
    return this.tokens.get(hash) ?? null;
  }

  async hasGrant(tag: string, userId: string): Promise<boolean> {
    return this.grants.has(`${tag}\0${userId}`);
  }
}

export class MemoryBucket implements Bucket {
  objects = new Map<string, ObjectBody>();
  async put(key: string, bytes: Uint8Array, contentType: string): Promise<void> {
    this.objects.set(key, { bytes, contentType });
  }
  async get(key: string): Promise<ObjectBody | null> {
    return this.objects.get(key) ?? null;
  }
}

function isActive(status: JobStatus): boolean {
  return status !== "queued" && status !== "done" && status !== "failed";
}

function now(): string {
  return new Date().toISOString();
}
