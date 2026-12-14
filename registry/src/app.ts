// App wiring: route table, auth fan-out, rate limits, error mapping.
// createApp is runtime-agnostic: the Worker entry and the local dev server
// both build the same app over different Store/Bucket adapters.

import { ApiError, apiError, json } from "./lib/http.ts";
import { authenticate } from "./lib/auth.ts";
import { RateLimiter, clientIp, rateLimitHeaders } from "./lib/ratelimit.ts";
import type { Env } from "./types.ts";
import type { Bucket, Store } from "./store/store.ts";
import type { AppContext, Route } from "./routes/ctx.ts";
import { jobRoutes } from "./routes/jobs.ts";
import { skillRoutes } from "./routes/skills.ts";
import { githubRoutes } from "./routes/github.ts";
import { deliveryRoutes } from "./routes/delivery.ts";
import { mcpRoutes } from "./routes/mcp.ts";

const ROUTES: Route[] = [...jobRoutes, ...skillRoutes, ...githubRoutes, ...deliveryRoutes, ...mcpRoutes];

export interface AppOptions {
  store: Store;
  bucket: Bucket;
  env: Env;
  enqueueWebhook?: (jobId: string) => Promise<void>;
  now?: () => Date;
}

export function createApp(opts: AppOptions): { fetch: (req: Request) => Promise<Response> } {
  const readLimiter = new RateLimiter(120, 120 / 60_000);
  const writeLimiter = new RateLimiter(30, 30 / 60_000);
  const webhookLimiter = new RateLimiter(10, 10 / 60_000);

  return {
    async fetch(req: Request): Promise<Response> {
      try {
        const url = new URL(req.url);
        if (req.method === "GET" && url.pathname === "/health") {
          return json({ ok: true, service: "skillgen-registry" });
        }
        const effectiveMethod = req.method === "HEAD" ? "GET" : req.method;
        const route = ROUTES.find((r) => r.method === effectiveMethod && r.pattern.test(url.pathname));
        if (!route) return apiError("not-found", `no route for ${req.method} ${url.pathname}`, 404);

        // Rate limit before auth: webhook has its own tight bucket, writes
        // share one, reads share a generous one.
        const ip = clientIp(req);
        const limiter = url.pathname.startsWith("/v1/github/")
          ? webhookLimiter
          : req.method === "GET" || req.method === "HEAD"
            ? readLimiter
            : writeLimiter;
        const verdict = limiter.check(`${ip}`);
        if (!verdict.allowed) {
          return json({ error: { code: "rate-limited", message: "slow down" } }, 429, {
            ...rateLimitHeaders(verdict),
            "retry-after": String(Math.max(1, Math.ceil(verdict.resetAfterMs / 1000))),
          });
        }

        const auth = await authenticate(req, opts.env, opts.store);
        const ctx: AppContext = {
          store: opts.store,
          bucket: opts.bucket,
          env: opts.env,
          auth,
          enqueueWebhook: opts.enqueueWebhook ?? (async () => {}),
          readLimiter,
          writeLimiter,
          webhookLimiter,
          now: opts.now ?? (() => new Date()),
        };
        const match = url.pathname.match(route.pattern) as RegExpMatchArray;
        const res = await route.handler(req, ctx, match);
        const headers = new Headers(res.headers);
        for (const [k, v] of Object.entries(rateLimitHeaders(verdict))) headers.set(k, v);
        if (req.method === "HEAD") return new Response(null, { status: res.status, headers });
        return new Response(res.body, { status: res.status, headers });
      } catch (err) {
        if (err instanceof ApiError) return apiError(err.code, err.message, err.status);
        console.error("unhandled registry error", err);
        return apiError("internal", "internal error", 500);
      }
    },
  };
}
