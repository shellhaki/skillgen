// HTTP helpers: contract-shaped JSON responses, errors, and paging cursors.
// Errors: {error: {code, message}} with a matching HTTP status.
// Pages: {items: [...], next_cursor: "..."|null} with opaque cursors.

export function json(data: unknown, status = 200, headers?: HeadersInit): Response {
  return new Response(JSON.stringify(data), {
    status,
    headers: { "content-type": "application/json; charset=utf-8", ...headers },
  });
}

export function apiError(code: string, message: string, status: number): Response {
  return json({ error: { code, message } }, status);
}

export async function readJson(req: Request, maxBytes = 4 * 1024 * 1024): Promise<unknown> {
  const text = await req.text();
  if (text.length > maxBytes) throw apiErrorObj("body-too-large", "request body exceeds limit", 413);
  if (!text) return {};
  try {
    return JSON.parse(text);
  } catch {
    throw apiErrorObj("bad-json", "request body is not valid JSON", 400);
  }
}

/** Error value thrown for expected failures; the app renders it as {error}. */
export class ApiError extends Error {
  code: string;
  status: number;
  constructor(code: string, message: string, status: number) {
    super(message);
    this.code = code;
    this.status = status;
  }
}

export function apiErrorObj(code: string, message: string, status: number): ApiError {
  return new ApiError(code, message, status);
}

/** Opaque offset cursor: base64url(JSON.stringify({offset})). */
export function encodeCursor(offset: number): string {
  return btoa(JSON.stringify({ offset })).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
}

export function decodeCursor(cursor: string | null): number {
  if (!cursor) return 0;
  try {
    const padded = cursor.replace(/-/g, "+").replace(/_/g, "/");
    const offset = (JSON.parse(atob(padded)) as { offset: unknown }).offset;
    if (typeof offset !== "number" || offset < 0 || !Number.isInteger(offset)) throw new Error();
    return offset;
  } catch {
    throw apiErrorObj("bad-cursor", "invalid paging cursor", 400);
  }
}

export function page<T>(items: T[], offset: number, limit: number): { items: T[]; next_cursor: string | null } {
  const slice = items.slice(offset, offset + limit);
  const next = offset + limit < items.length ? encodeCursor(offset + limit) : null;
  return { items: slice, next_cursor: next };
}
