-- skillgen D1 schema. Minimum tables from contracts/API.md plus indexes
-- on the real access paths. Apply: wrangler d1 execute skillgen --file=schema.sql
PRAGMA journal_mode = WAL;

CREATE TABLE IF NOT EXISTS skills (
  tag TEXT PRIMARY KEY,          -- <owner>/<repo> lowercase, or local/<name>
  owner TEXT NOT NULL,            -- user id or github login that reserved it
  visibility TEXT NOT NULL DEFAULT 'public' CHECK (visibility IN ('public','private')),
  repo TEXT,                      -- linked github repo (owner/repo) for webhooks, nullable
  created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_skills_repo ON skills(repo);

CREATE TABLE IF NOT EXISTS versions (
  tag TEXT NOT NULL,
  v INTEGER NOT NULL,
  "commit" TEXT, -- quoted: COMMIT is a reserved word in SQLite
  created_at TEXT NOT NULL,
  job_id TEXT,
  manifest_json TEXT NOT NULL,
  PRIMARY KEY (tag, v)
);
CREATE INDEX IF NOT EXISTS idx_versions_tag_v ON versions(tag, v DESC);

CREATE TABLE IF NOT EXISTS jobs (
  id TEXT PRIMARY KEY,
  tag TEXT,                       -- target tag, may be null until complete
  status TEXT NOT NULL DEFAULT 'queued',
  source_json TEXT NOT NULL,
  lease_until TEXT,               -- ISO time; expired lease returns job to queued
  error TEXT,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_jobs_status ON jobs(status, created_at);
CREATE INDEX IF NOT EXISTS idx_jobs_tag ON jobs(tag, created_at);

CREATE TABLE IF NOT EXISTS users (
  id TEXT PRIMARY KEY,
  github_login TEXT,
  created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS tokens (
  id TEXT PRIMARY KEY,
  user_id TEXT NOT NULL REFERENCES users(id),
  scope TEXT NOT NULL DEFAULT 'user',  -- user | admin | runner
  hash TEXT NOT NULL UNIQUE,           -- lowercase hex sha256 of the bearer token
  created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_tokens_hash ON tokens(hash);

CREATE TABLE IF NOT EXISTS grants (
  tag TEXT NOT NULL,
  user_id TEXT NOT NULL,
  PRIMARY KEY (tag, user_id)
);
