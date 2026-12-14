// Local-dev Store over node:sqlite. Applies schema.sql on open, so the dev
// server exercises the same schema the Worker runs on D1. Node-only module
// (imported by local/dev.ts, never by the Worker entry).

import { DatabaseSync } from "node:sqlite";
import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import type { JobRow, JobStatus, SkillRow, TokenRow, VersionRow } from "../types.ts";
import type { Store } from "../store/store.ts";

const ROOT = join(dirname(fileURLToPath(import.meta.url)), "..", "..");

export class SqliteStore implements Store {
  private db: DatabaseSync;

  constructor(path = ":memory:") {
    this.db = new DatabaseSync(path);
    const schema = readFileSync(join(ROOT, "schema.sql"), "utf-8");
    this.db.exec(schema);
  }

  close(): void {
    this.db.close();
  }

  async getSkill(tag: string): Promise<SkillRow | null> {
    return (this.db.prepare("SELECT * FROM skills WHERE tag = ?").get(tag) as unknown as SkillRow | undefined) ?? null;
  }

  async reserveSkill(tag: string, owner: string, visibility: string, repo: string | null): Promise<boolean> {
    if (await this.getSkill(tag)) return false;
    this.db
      .prepare("INSERT INTO skills (tag, owner, visibility, repo, created_at) VALUES (?, ?, ?, ?, ?)")
      .run(tag, owner, visibility, repo, new Date().toISOString());
    return true;
  }

  async listSkills(q: string): Promise<SkillRow[]> {
    const needle = q.trim().toLowerCase();
    if (!needle) return this.db.prepare("SELECT * FROM skills ORDER BY tag").all() as unknown as SkillRow[];
    return this.db.prepare("SELECT * FROM skills WHERE tag LIKE ? ORDER BY tag").all(`%${needle}%`) as unknown as SkillRow[];
  }

  async skillsByRepo(repo: string): Promise<SkillRow[]> {
    return this.db.prepare("SELECT * FROM skills WHERE repo = ?").all(repo) as unknown as SkillRow[];
  }

  async latestVersion(tag: string): Promise<VersionRow | null> {
    return (
      (this.db.prepare("SELECT * FROM versions WHERE tag = ? ORDER BY v DESC LIMIT 1").get(tag) as
        | VersionRow
        | undefined) ?? null
    );
  }

  async getVersion(tag: string, v: number): Promise<VersionRow | null> {
    return (
      (this.db.prepare("SELECT * FROM versions WHERE tag = ? AND v = ?").get(tag, v) as unknown as VersionRow | undefined) ?? null
    );
  }

  async listVersions(tag: string): Promise<VersionRow[]> {
    return this.db.prepare("SELECT * FROM versions WHERE tag = ? ORDER BY v ASC").all(tag) as unknown as VersionRow[];
  }

  async insertVersion(row: VersionRow): Promise<void> {
    this.db
      .prepare('INSERT INTO versions (tag, v, "commit", created_at, job_id, manifest_json) VALUES (?, ?, ?, ?, ?, ?)')
      .run(row.tag, row.v, row.commit, row.created_at, row.job_id, row.manifest_json);
  }

  async createJob(row: JobRow): Promise<void> {
    this.db
      .prepare(
        "INSERT INTO jobs (id, tag, status, source_json, lease_until, error, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)",
      )
      .run(row.id, row.tag, row.status, row.source_json, row.lease_until, row.error, row.created_at, row.updated_at);
  }

  async getJob(id: string): Promise<JobRow | null> {
    return (this.db.prepare("SELECT * FROM jobs WHERE id = ?").get(id) as unknown as JobRow | undefined) ?? null;
  }

  async listJobs(tag: string | null, status: string | null): Promise<JobRow[]> {
    let query = "SELECT * FROM jobs";
    const clauses: string[] = [];
    const args: Array<string | number | null> = [];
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
    return this.db.prepare(query).all(...args) as unknown as JobRow[];
  }

  async claimNext(nowIso: string, leaseUntilIso: string): Promise<JobRow | null> {
    // Same atomic single-statement claim as the D1 adapter.
    const row = this.db
      .prepare(
        `UPDATE jobs SET status = 'claimed', lease_until = ?, updated_at = ?
         WHERE id = (
           SELECT id FROM jobs
           WHERE status = 'queued'
              OR (status NOT IN ('queued','done','failed') AND lease_until IS NOT NULL AND lease_until <= ?)
           ORDER BY created_at ASC LIMIT 1
         ) RETURNING *`,
      )
      .get(leaseUntilIso, nowIso, nowIso) as unknown as JobRow | undefined;
    return row ?? null;
  }

  async heartbeat(id: string, leaseUntilIso: string): Promise<boolean> {
    const row = this.db
      .prepare(
        `UPDATE jobs SET lease_until = ?, updated_at = ?
         WHERE id = ? AND status NOT IN ('queued','done','failed') RETURNING id`,
      )
      .get(leaseUntilIso, new Date().toISOString(), id) as unknown as { id: string } | undefined;
    return row !== undefined;
  }

  async setJobStatus(id: string, status: JobStatus, error?: string | null): Promise<boolean> {
    const row = this.db
      .prepare("UPDATE jobs SET status = ?, updated_at = ?, error = COALESCE(?, error) WHERE id = ? RETURNING id")
      .get(status, new Date().toISOString(), error ?? null, id) as unknown as { id: string } | undefined;
    return row !== undefined;
  }

  async finishJob(id: string, tag: string): Promise<boolean> {
    const row = this.db
      .prepare("UPDATE jobs SET tag = ?, status = 'done', lease_until = NULL, updated_at = ? WHERE id = ? RETURNING id")
      .get(tag, new Date().toISOString(), id) as unknown as { id: string } | undefined;
    return row !== undefined;
  }

  async findTokenByHash(hash: string): Promise<TokenRow | null> {
    return (
      (this.db.prepare("SELECT * FROM tokens WHERE hash = ?").get(hash) as unknown as TokenRow | undefined) ?? null
    );
  }

  async hasGrant(tag: string, userId: string): Promise<boolean> {
    const row = this.db.prepare("SELECT 1 AS ok FROM grants WHERE tag = ? AND user_id = ?").get(tag, userId) as
      | { ok: number }
      | undefined;
    return row !== undefined;
  }

  /** Seed helper for the dev server (not part of the Store contract). */
  exec(sql: string, ...args: Array<string | number | null>): void {
    this.db.prepare(sql).run(...args);
  }
}
