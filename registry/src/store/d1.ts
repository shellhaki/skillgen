// Production adapters: D1-backed Store and R2-backed Bucket for the Worker.
// Bindings are typed structurally (minimal surface) so the app compiles and
// tests without Cloudflare packages installed.

import type { JobRow, SkillRow, TokenRow, VersionRow } from "../types.ts";
import type { JobStatus } from "../types.ts";
import type { Bucket, ObjectBody, Store } from "./store.ts";

export interface D1Result<T = Record<string, unknown>> {
  results: T[];
  success: boolean;
}

export interface D1Prepared {
  bind(...values: unknown[]): D1Prepared;
  first<T = Record<string, unknown>>(): Promise<T | null>;
  all<T = Record<string, unknown>>(): Promise<D1Result<T>>;
  run(): Promise<unknown>;
}

export interface D1Database {
  prepare(query: string): D1Prepared;
  batch(statements: D1Prepared[]): Promise<unknown[]>;
}

export interface R2Object {
  arrayBuffer(): Promise<ArrayBuffer>;
}

export interface R2BucketBinding {
  put(key: string, value: Uint8Array, options?: { httpMetadata?: { contentType?: string } }): Promise<unknown>;
  get(key: string): Promise<(R2Object & { httpMetadata?: { contentType?: string } }) | null>;
}

export class D1Store implements Store {
  private db: D1Database;
  constructor(db: D1Database) {
    this.db = db;
  }

  async getSkill(tag: string): Promise<SkillRow | null> {
    return this.db.prepare("SELECT * FROM skills WHERE tag = ?").bind(tag).first<SkillRow>();
  }

  async reserveSkill(tag: string, owner: string, visibility: string, repo: string | null): Promise<boolean> {
    const existing = await this.getSkill(tag);
    if (existing) return false;
    await this.db
      .prepare("INSERT INTO skills (tag, owner, visibility, repo, created_at) VALUES (?, ?, ?, ?, ?)")
      .bind(tag, owner, visibility, repo, new Date().toISOString())
      .run();
    return true;
  }

  async listSkills(q: string): Promise<SkillRow[]> {
    const needle = q.trim().toLowerCase();
    if (!needle) {
      const res = await this.db.prepare("SELECT * FROM skills ORDER BY tag").all<SkillRow>();
      return res.results;
    }
    const res = await this.db
      .prepare("SELECT * FROM skills WHERE tag LIKE ? ORDER BY tag")
      .bind(`%${needle}%`)
      .all<SkillRow>();
    return res.results;
  }

  async skillsByRepo(repo: string): Promise<SkillRow[]> {
    const res = await this.db.prepare("SELECT * FROM skills WHERE repo = ?").bind(repo).all<SkillRow>();
    return res.results;
  }

  async latestVersion(tag: string): Promise<VersionRow | null> {
    return this.db
      .prepare("SELECT * FROM versions WHERE tag = ? ORDER BY v DESC LIMIT 1")
      .bind(tag)
      .first<VersionRow>();
  }

  async getVersion(tag: string, v: number): Promise<VersionRow | null> {
    return this.db
      .prepare("SELECT * FROM versions WHERE tag = ? AND v = ?")
      .bind(tag, v)
      .first<VersionRow>();
  }

  async listVersions(tag: string): Promise<VersionRow[]> {
    const res = await this.db
      .prepare("SELECT * FROM versions WHERE tag = ? ORDER BY v ASC")
      .bind(tag)
      .all<VersionRow>();
    return res.results;
  }

  async insertVersion(row: VersionRow): Promise<void> {
    await this.db
      .prepare('INSERT INTO versions (tag, v, "commit", created_at, job_id, manifest_json) VALUES (?, ?, ?, ?, ?, ?)')
      .bind(row.tag, row.v, row.commit, row.created_at, row.job_id, row.manifest_json)
      .run();
  }

  async createJob(row: JobRow): Promise<void> {
    await this.db
      .prepare(
        "INSERT INTO jobs (id, tag, status, source_json, lease_until, error, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)",
      )
      .bind(row.id, row.tag, row.status, row.source_json, row.lease_until, row.error, row.created_at, row.updated_at)
      .run();
  }

  async getJob(id: string): Promise<JobRow | null> {
    return this.db.prepare("SELECT * FROM jobs WHERE id = ?").bind(id).first<JobRow>();
  }

  async listJobs(tag: string | null, status: string | null): Promise<JobRow[]> {
    let query = "SELECT * FROM jobs";
    const clauses: string[] = [];
    const args: unknown[] = [];
    if (tag) {
      clauses.push("tag = ?");
      args.push(tag);
    }
    if (status) {
      clauses.push("status = ?");
      args.push(status);
    }
    if (clauses.length > 0) query += " WHERE " + clauses.join(" AND ");
    query += " ORDER BY created_at DESC";
    const res = await this.db.prepare(query).bind(...args).all<JobRow>();
    return res.results;
  }

  /** Single-statement atomic claim: the oldest queued job, or an active job
   *  whose lease expired (returned to the pool per ARCHITECTURE.md). */
  async claimNext(nowIso: string, leaseUntilIso: string): Promise<JobRow | null> {
    const row = await this.db
      .prepare(
        `UPDATE jobs SET status = 'claimed', lease_until = ?, updated_at = ?
         WHERE id = (
           SELECT id FROM jobs
           WHERE status = 'queued'
              OR (status NOT IN ('queued','done','failed') AND lease_until IS NOT NULL AND lease_until <= ?)
           ORDER BY created_at ASC LIMIT 1
         ) RETURNING *`,
      )
      .bind(leaseUntilIso, nowIso, nowIso)
      .first<JobRow>();
    return row;
  }

  async heartbeat(id: string, leaseUntilIso: string): Promise<boolean> {
    const row = await this.db
      .prepare(
        `UPDATE jobs SET lease_until = ?, updated_at = ?
         WHERE id = ? AND status NOT IN ('queued','done','failed') RETURNING id`,
      )
      .bind(leaseUntilIso, new Date().toISOString(), id)
      .first<{ id: string }>();
    return row !== null;
  }

  async setJobStatus(id: string, status: JobStatus, error?: string | null): Promise<boolean> {
    const row = await this.db
      .prepare("UPDATE jobs SET status = ?, updated_at = ?, error = COALESCE(?, error) WHERE id = ? RETURNING id")
      .bind(status, new Date().toISOString(), error ?? null, id)
      .first<{ id: string }>();
    return row !== null;
  }

  async finishJob(id: string, tag: string): Promise<boolean> {
    const row = await this.db
      .prepare("UPDATE jobs SET tag = ?, status = 'done', lease_until = NULL, updated_at = ? WHERE id = ? RETURNING id")
      .bind(tag, new Date().toISOString(), id)
      .first<{ id: string }>();
    return row !== null;
  }

  async findTokenByHash(hash: string): Promise<TokenRow | null> {
    return this.db.prepare("SELECT * FROM tokens WHERE hash = ?").bind(hash).first<TokenRow>();
  }

  async hasGrant(tag: string, userId: string): Promise<boolean> {
    const row = await this.db
      .prepare("SELECT 1 AS ok FROM grants WHERE tag = ? AND user_id = ?")
      .bind(tag, userId)
      .first<{ ok: number }>();
    return row !== null;
  }
}

export class R2BucketAdapter implements Bucket {
  private bucket: R2BucketBinding;
  constructor(bucket: R2BucketBinding) {
    this.bucket = bucket;
  }

  async put(key: string, bytes: Uint8Array, contentType: string): Promise<void> {
    await this.bucket.put(key, bytes, { httpMetadata: { contentType } });
  }

  async get(key: string): Promise<ObjectBody | null> {
    const obj = await this.bucket.get(key);
    if (!obj) return null;
    const bytes = new Uint8Array(await obj.arrayBuffer());
    return { bytes, contentType: obj.httpMetadata?.contentType ?? "application/octet-stream" };
  }
}
