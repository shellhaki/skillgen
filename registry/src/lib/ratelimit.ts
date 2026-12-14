// Best-effort token-bucket rate limiter. In the Worker each isolate keeps its
// own buckets, so this blunts bursts rather than enforcing a global quota;
// documented as such in the README. Limits: 120 rpm per IP on reads,
// 30 rpm per IP on writes, 10 rpm per IP on the GitHub webhook.

export interface RateLimit {
  limit: number;
  remaining: number;
  resetAfterMs: number;
  allowed: boolean;
}

interface BucketState {
  tokens: number;
  updatedAt: number;
}

export class RateLimiter {
  private buckets = new Map<string, BucketState>();
  private capacity: number;
  private refillPerMs: number;
  constructor(capacity: number, refillPerMs: number) {
    this.capacity = capacity;
    this.refillPerMs = refillPerMs;
  }

  check(key: string, now = Date.now()): RateLimit {
    let bucket = this.buckets.get(key);
    if (!bucket) {
      bucket = { tokens: this.capacity, updatedAt: now };
      this.buckets.set(key, bucket);
    }
    const elapsed = Math.max(0, now - bucket.updatedAt);
    bucket.tokens = Math.min(this.capacity, bucket.tokens + elapsed * this.refillPerMs);
    bucket.updatedAt = now;
    if (bucket.tokens >= 1) {
      bucket.tokens -= 1;
      return { limit: this.capacity, remaining: Math.floor(bucket.tokens), resetAfterMs: 0, allowed: true };
    }
    const resetAfterMs = Math.ceil((1 - bucket.tokens) / this.refillPerMs);
    // Occasional sweep so the map cannot grow without bound.
    if (this.buckets.size > 10000) this.buckets.clear();
    return { limit: this.capacity, remaining: 0, resetAfterMs, allowed: false };
  }
}

export function rateLimitHeaders(result: RateLimit): Record<string, string> {
  return {
    "x-ratelimit-limit": String(result.limit),
    "x-ratelimit-remaining": String(result.remaining),
  };
}

export function clientIp(req: Request): string {
  return (
    req.headers.get("cf-connecting-ip") ??
    req.headers.get("x-forwarded-for")?.split(",")[0].trim() ??
    "unknown"
  );
}
