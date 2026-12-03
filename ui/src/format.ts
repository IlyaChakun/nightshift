const units: [string, number][] = [
  ["d", 86400],
  ["h", 3600],
  ["min", 60],
];

/** How long ago an RFC 3339 time was, in the largest whole unit. */
export function ago(iso: string, now = Date.now()): string {
  const s = Math.max(0, Math.round((now - Date.parse(iso)) / 1000));
  for (const [name, size] of units) {
    if (s >= size) return `${Math.floor(s / size)} ${name} ago`;
  }
  return "just now";
}

/** A time in the browser's zone, to the minute. */
export function when(iso: string): string {
  return new Date(iso).toLocaleString(undefined, {
    month: "short",
    day: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  });
}

export function usd(n: number): string {
  return `$${n.toFixed(2)}`;
}

/** State names are snake_case in the book; people read words. */
export function words(state: string): string {
  return state.replaceAll("_", " ");
}
