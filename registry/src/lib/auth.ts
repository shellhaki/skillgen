// Auth: env tokens for admin/runner plus sha256-hashed user tokens in D1.
// Public reads need no auth. All writes need a bearer token. Private skills
// need a bearer token with a grant, on API and delivery alike.

import { apiErrorObj } from "./http.ts";
import type { AuthContext, Env } from "../types.ts";
import type { Store } from "../store/store.ts";

export async function sha256Hex(text: string): Promise<string> {
  const digest = await crypto.subtle.digest("SHA-256", new TextEncoder().encode(text));
  return [...new Uint8Array(digest)].map((b) => b.toString(16).padStart(2, "0")).join("");
}

export function bearerToken(req: Request): string | null {
  const header = req.headers.get("authorization");
  if (!header) return null;
  const [scheme, token] = header.split(" ", 2);
  if (scheme.toLowerCase() !== "bearer" || !token) return null;
  return token;
}

export async function authenticate(req: Request, env: Env, store: Store): Promise<AuthContext> {
  const token = bearerToken(req);
  if (!token) return { userId: null, scope: "none" };
  if (env.RUNNER_TOKEN && token === env.RUNNER_TOKEN) return { userId: null, scope: "runner" };
  if (env.REGISTRY_ADMIN_TOKEN && token === env.REGISTRY_ADMIN_TOKEN) return { userId: null, scope: "admin" };
  const row = await store.findTokenByHash(await sha256Hex(token));
  if (!row) return { userId: null, scope: "none" };
  const scope = row.scope === "admin" || row.scope === "runner" ? row.scope : "user";
  return { userId: row.user_id, scope };
}

export function requireWriter(auth: AuthContext): void {
  if (auth.scope === "none") throw apiErrorObj("unauthorized", "bearer token required", 401);
}

export function requireRunner(auth: AuthContext): void {
  if (auth.scope !== "runner" && auth.scope !== "admin") {
    throw apiErrorObj("forbidden", "runner scope required", 403);
  }
}

/** Private-skill gate shared by API and delivery reads. */
export async function canReadTag(
  auth: AuthContext,
  store: Store,
  tag: string,
  visibility: string | null,
): Promise<boolean> {
  if (visibility !== "private") return true;
  if (auth.scope === "admin" || auth.scope === "runner") return true;
  if (auth.scope === "user" && auth.userId) {
    return store.hasGrant(tag, auth.userId);
  }
  return false;
}
