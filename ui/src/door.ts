// The chat door (ADR 0039): the only writes the app sends, POST under /door/ with a JSON body. It
// has no sign-in: the page is local only (docs/decisions.md, 2026-12-04).

/** A refusal from the door: 409 carries the door's reason, 404 a tenant that does not let the page write. */
export class DoorError extends Error {
  constructor(
    readonly status: number,
    message: string,
  ) {
    super(message);
  }
}

export async function door<T = unknown>(path: string, body: unknown): Promise<T | null> {
  const r = await fetch(path, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
  if (r.ok) return r.status === 204 ? null : ((await r.json()) as T);
  let detail = "";
  try {
    detail = ((await r.json()) as { detail?: string }).detail ?? "";
  } catch {
    // a proxy error page is not JSON
  }
  throw new DoorError(r.status, detail || r.statusText || `error ${r.status}`);
}
