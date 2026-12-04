// The chat door (ADR 0039): the only writes the app sends, POST under /door/ with a JSON body. The
// door's session cookie is HttpOnly, so this file never sees it; a 401 means "sign in first".

/** A refusal from the door: status 401 asks for the sign-in, 409 carries the door's reason. */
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
    credentials: "same-origin",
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

export const signIn = (token: string) => door("/door/v1/session", { token });
