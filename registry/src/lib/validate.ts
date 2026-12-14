// Input validation: tags, job sources, manifests, delivery paths.

import { apiErrorObj } from "./http.ts";
import type { JobSource } from "../types.ts";

export const MAX_UPLOAD_FILES = 500;
export const MAX_UPLOAD_BYTES = 2 * 1024 * 1024;

const TAG_RE = /^[a-z0-9][a-z0-9._-]*\/[a-z0-9][a-z0-9._-]*$/;

export function normalizeTag(raw: string): string {
  const tag = raw.trim().toLowerCase();
  if (!TAG_RE.test(tag)) {
    throw apiErrorObj("bad-tag", `invalid skill tag ${JSON.stringify(raw)}; want <owner>/<repo> lowercase`, 400);
  }
  if (tag.length > 200) throw apiErrorObj("bad-tag", "skill tag too long", 400);
  return tag;
}

export function normalizeLocalName(raw: string): string {
  const slug = raw
    .trim()
    .toLowerCase()
    .replace(/[^a-z0-9._-]+/g, "-")
    .replace(/^-+|-+$/g, "");
  if (!slug) throw apiErrorObj("bad-tag", "local skill name is empty after slugify", 400);
  return `local/${slug}`;
}

function isRecord(v: unknown): v is Record<string, unknown> {
  return typeof v === "object" && v !== null && !Array.isArray(v);
}

export function parseJobSource(input: unknown): JobSource {
  if (!isRecord(input) || typeof input.type !== "string") {
    throw apiErrorObj("bad-source", "source.type is required", 400);
  }
  const { type } = input;
  if (type !== "github-public" && type !== "github-private" && type !== "upload") {
    throw apiErrorObj("bad-source", `unknown source.type ${JSON.stringify(type)}`, 400);
  }
  const source: JobSource = { type };
  if (type === "github-public" || type === "github-private") {
    if (typeof input.repo !== "string" || !input.repo) {
      throw apiErrorObj("bad-source", "source.repo is required for github sources", 400);
    }
    source.repo = input.repo.trim().toLowerCase();
    if (typeof input.ref === "string" && input.ref) source.ref = input.ref;
  }
  if (type === "upload") {
    if (!Array.isArray(input.files) || input.files.length === 0) {
      throw apiErrorObj("bad-source", "source.files[] is required for upload sources", 400);
    }
    if (input.files.length > MAX_UPLOAD_FILES) {
      throw apiErrorObj("files-capped", `upload capped at ${MAX_UPLOAD_FILES} files`, 400);
    }
    let total = 0;
    source.files = input.files.map((f, i) => {
      if (!isRecord(f) || typeof f.path !== "string" || typeof f.sha256 !== "string" || typeof f.content_b64 !== "string") {
        throw apiErrorObj("bad-source", `source.files[${i}] needs {path, sha256, content_b64}`, 400);
      }
      if (f.path.includes("..")) throw apiErrorObj("bad-source", `source.files[${i}].path escapes root`, 400);
      total += f.content_b64.length;
      return { path: f.path, sha256: f.sha256, content_b64: f.content_b64 };
    });
    // base64 inflates ~4/3; compare decoded size against the 2 MiB cap.
    if (Math.ceil((total * 3) / 4) > MAX_UPLOAD_BYTES) {
      throw apiErrorObj("files-capped", "upload capped at 2 MiB total", 400);
    }
  }
  if (input.base_version !== undefined) {
    if (typeof input.base_version !== "number" || !Number.isInteger(input.base_version) || input.base_version < 1) {
      throw apiErrorObj("bad-source", "base_version must be a positive integer", 400);
    }
    source.base_version = input.base_version;
  }
  if (input.changed_files !== undefined) {
    if (!Array.isArray(input.changed_files) || !input.changed_files.every((f) => typeof f === "string")) {
      throw apiErrorObj("bad-source", "changed_files must be a string array", 400);
    }
    source.changed_files = input.changed_files as string[];
  }
  return source;
}

export interface PublishManifest {
  skill: string;
  tag: string;
  version?: number;
  source_repo?: string;
  source_commit?: string;
  generated_at?: string;
  generator?: { model?: string; runner?: string };
  entry: string;
  bundle?: string;
  files: Array<{ path: string; size: number; sha256: string }>;
}

/** Validate the manifest the runner submits on /complete. Version is assigned
 *  by the registry (existing latest + 1), so a runner-supplied version is
 *  accepted only when it matches the assigned one. */
export function parsePublishManifest(input: unknown): PublishManifest {
  if (!isRecord(input)) throw apiErrorObj("bad-manifest", "manifest must be an object", 400);
  const { skill, tag, entry, files } = input;
  if (typeof skill !== "string" || !skill) throw apiErrorObj("bad-manifest", "manifest.skill is required", 400);
  if (typeof tag !== "string" || !tag) throw apiErrorObj("bad-manifest", "manifest.tag is required", 400);
  if (typeof entry !== "string" || !entry) throw apiErrorObj("bad-manifest", "manifest.entry is required", 400);
  if (!Array.isArray(files) || files.length === 0) {
    throw apiErrorObj("bad-manifest", "manifest.files[] must list every file", 400);
  }
  for (const [i, f] of files.entries()) {
    if (!isRecord(f) || typeof f.path !== "string" || typeof f.size !== "number" || typeof f.sha256 !== "string") {
      throw apiErrorObj("bad-manifest", `manifest.files[${i}] needs {path, size, sha256}`, 400);
    }
    if (f.path.includes("..")) throw apiErrorObj("bad-manifest", `manifest.files[${i}].path escapes root`, 400);
  }
  return input as unknown as PublishManifest;
}

/** Reject delivery paths that escape the version prefix. */
export function normalizeDeliveryPath(raw: string): string {
  const cleaned = raw.split("?")[0].split("#")[0];
  const parts = cleaned.split("/").filter((p) => p && p !== ".");
  if (parts.some((p) => p === "..")) throw apiErrorObj("bad-path", "path escapes skill root", 400);
  if (parts.length === 0) throw apiErrorObj("bad-path", "path is required", 400);
  return parts.join("/");
}
