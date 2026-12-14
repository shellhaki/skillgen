// Per-request context shared by all routes.

import type { AuthContext, Env } from "../types.ts";
import type { Bucket, Store } from "../store/store.ts";
import { RateLimiter } from "../lib/ratelimit.ts";

export interface AppContext {
  store: Store;
  bucket: Bucket;
  env: Env;
  auth: AuthContext;
  /** Enqueue a webhook-derived job id for async processing (Queue binding in
   *  production; synchronous no-op locally). */
  enqueueWebhook: (jobId: string) => Promise<void>;
  readLimiter: RateLimiter;
  writeLimiter: RateLimiter;
  webhookLimiter: RateLimiter;
  /** Clock override for tests. */
  now: () => Date;
}

export interface Route {
  method: string;
  pattern: RegExp;
  handler: (req: Request, ctx: AppContext, match: RegExpMatchArray) => Promise<Response>;
}
