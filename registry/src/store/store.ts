// Storage interfaces. The app depends only on these; adapters:
// - D1+R2 in the Worker (store/d1.ts)
// - node:sqlite + filesystem for local dev (local/)
// - in-memory fakes for tests (store/memory.ts)

import type { JobRow, JobStatus, SkillRow, TokenRow, VersionRow } from "../types.ts";

export interface ListOpts {
  limit: number;
  offset: number;
}

export interface Store {
  // -- skills --
  getSkill(tag: string): Promise<SkillRow | null>;
  /** Insert a new skill row; returns false when the tag is already taken. */
  reserveSkill(tag: string, owner: string, visibility: string, repo: string | null): Promise<boolean>;
  listSkills(q: string): Promise<SkillRow[]>; // newest last; caller pages
  skillsByRepo(repo: string): Promise<SkillRow[]>;

  // -- versions --
  latestVersion(tag: string): Promise<VersionRow | null>;
  getVersion(tag: string, v: number): Promise<VersionRow | null>;
  listVersions(tag: string): Promise<VersionRow[]>;
  insertVersion(row: VersionRow): Promise<void>;

  // -- jobs --
  createJob(row: JobRow): Promise<void>;
  getJob(id: string): Promise<JobRow | null>;
  listJobs(tag: string | null, status: string | null): Promise<JobRow[]>;
  /** Atomically lease the oldest queued (or expired-lease) job. */
  claimNext(nowIso: string, leaseUntilIso: string): Promise<JobRow | null>;
  heartbeat(id: string, leaseUntilIso: string): Promise<boolean>;
  setJobStatus(id: string, status: JobStatus, error?: string | null): Promise<boolean>;
  /** Set tag + done in one step; returns false when the job is missing. */
  finishJob(id: string, tag: string): Promise<boolean>;

  // -- users / tokens / grants --
  findTokenByHash(hash: string): Promise<TokenRow | null>;
  hasGrant(tag: string, userId: string): Promise<boolean>;
}

export interface ObjectBody {
  bytes: Uint8Array;
  contentType: string;
}

export interface Bucket {
  put(key: string, bytes: Uint8Array, contentType: string): Promise<void>;
  get(key: string): Promise<ObjectBody | null>;
}

export function objectKey(tag: string, v: number, path: string): string {
  return `skills/${tag}/v${v}/${path}`;
}
