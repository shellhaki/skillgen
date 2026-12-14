// Shared row and environment types. Storage stays behind the Store/Bucket
// interfaces in store.ts so the same app runs on D1+R2, node:sqlite+fs,
// and the in-memory fakes used by tests.

export interface Env {
  REGISTRY_ADMIN_TOKEN?: string;
  RUNNER_TOKEN?: string;
  GITHUB_WEBHOOK_SECRET?: string;
  DELIVERY_BASE_URL?: string;
}

export type Visibility = "public" | "private";

export type JobStatus =
  | "queued"
  | "claimed"
  | "provisioning"
  | "scanning"
  | "generating"
  | "publishing"
  | "done"
  | "failed";

export interface SkillRow {
  tag: string;
  owner: string;
  visibility: Visibility;
  repo: string | null;
  created_at: string;
}

export interface VersionRow {
  tag: string;
  v: number;
  commit: string | null;
  created_at: string;
  job_id: string | null;
  manifest_json: string;
}

export interface JobRow {
  id: string;
  tag: string | null;
  status: JobStatus;
  source_json: string;
  lease_until: string | null;
  error: string | null;
  created_at: string;
  updated_at: string;
}

export interface TokenRow {
  id: string;
  user_id: string;
  scope: string;
  hash: string;
  created_at: string;
}

export interface JobSource {
  type: "github-public" | "github-private" | "upload";
  repo?: string;
  ref?: string;
  base_version?: number;
  changed_files?: string[];
  files?: Array<{ path: string; sha256: string; content_b64: string }>;
}

export interface AuthContext {
  userId: string | null; // null for runner/admin env tokens
  scope: "runner" | "admin" | "user" | "none";
}
