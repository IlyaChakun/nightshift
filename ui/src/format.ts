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

/** A time in the browser's zone, 24-hour, with the zone named, so it reads like the digest. */
export function when(iso: string): string {
  return new Date(iso).toLocaleString("en-GB", {
    day: "numeric",
    month: "short",
    hour: "2-digit",
    minute: "2-digit",
    hourCycle: "h23",
    timeZoneName: "short",
  });
}

export function usd(n: number): string {
  return `$${n.toFixed(2)}`;
}

/** State names are snake_case in the book; people read words. */
export function words(state: string): string {
  return state.replaceAll("_", " ");
}

/** A span of seconds in the largest two units, "2 h 5 min". */
export function duration(seconds: number): string {
  if (seconds < 60) return `${seconds} s`;
  const m = Math.floor(seconds / 60);
  if (m < 60) return `${m} min`;
  return `${Math.floor(m / 60)} h ${m % 60} min`;
}
