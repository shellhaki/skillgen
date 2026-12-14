// Cloudflare Worker entry. Wiring only: D1+R2 bindings become the Store and
// Bucket adapters, the Queue binding becomes enqueueWebhook.

import { createApp } from "./app.ts";
import { D1Store, R2BucketAdapter } from "./store/d1.ts";
import type { D1Database, R2BucketBinding } from "./store/d1.ts";
import type { Env } from "./types.ts";

interface WorkerEnv extends Env {
  DB: D1Database;
  SKILLS: R2BucketBinding;
  WEBHOOKS?: { send(message: unknown): Promise<void> };
}

export default {
  async fetch(req: Request, env: WorkerEnv): Promise<Response> {
    const app = createApp({
      store: new D1Store(env.DB),
      bucket: new R2BucketAdapter(env.SKILLS),
      env,
      enqueueWebhook: env.WEBHOOKS ? async (jobId: string) => void (await env.WEBHOOKS!.send({ job_id: jobId })) : undefined,
    });
    return app.fetch(req);
  },
};
