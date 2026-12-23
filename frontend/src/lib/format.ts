// Small presentation helpers shared across the app. Kept intentionally
// framework-agnostic.

/** Parse a backend timestamp (RFC3339 or SQLite "YYYY-MM-DD HH:MM:SS"). */
function parseDate(input: string | null | undefined): Date | null {
  if (!input) return null;
  const d = new Date(input);
  if (!Number.isNaN(d.getTime())) return d;
  // SQLite datetime strings are not ISO; normalize "YYYY-MM-DD HH:MM:SS" → "YYYY-MM-DDTHH:MM:SSZ" (UTC).
  const m = input.match(/^(\d{4})-(\d{2})-(\d{2})[ T](\d{2}):(\d{2}):(\d{2})/);
  if (m) {
    const t = new Date(Date.UTC(+m[1], +m[2] - 1, +m[3], +m[4], +m[5], +m[6]));
    if (!Number.isNaN(t.getTime())) return t;
  }
  return null;
}

/** Human date + time, or the raw string when it cannot be parsed. */
export function formatDateTime(input: string | null | undefined): string {
  const d = parseDate(input);
  if (!d) return input ?? "";
  return d.toLocaleString(undefined, {
    year: "numeric",
    month: "short",
    day: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  });
}

/** Human date only, or the raw string when it cannot be parsed. */
export function formatDate(input: string | null | undefined): string {
  const d = parseDate(input);
  if (!d) return input ?? "";
  return d.toLocaleDateString(undefined, {
    year: "numeric",
    month: "short",
    day: "numeric",
  });
}

/** Relative time such as "3 days ago"; falls back to an absolute date. */
export function formatRelative(input: string | null | undefined): string {
  const d = parseDate(input);
  if (!d) return formatDate(input);
  const diffMs = Date.now() - d.getTime();
  const sec = Math.round(diffMs / 1000);
  if (sec < 60) return "just now";
  const min = Math.round(sec / 60);
  if (min < 60) return `${min} min ago`;
  const hr = Math.round(min / 60);
  if (hr < 24) return `${hr} hr ago`;
  const day = Math.round(hr / 24);
  if (day < 30) return `${day} day${day === 1 ? "" : "s"} ago`;
  return formatDate(input);
}

/** Format a 0..1 ratio as a percentage. */
export function formatPercent(ratio: number): string {
  if (!Number.isFinite(ratio)) return "—";
  return `${Math.round(ratio * 100)}%`;
}

/** Truncate a string to `max` characters, ellipsizing with a space. */
export function truncate(value: string, max = 120): string {
  const s = (value ?? "").trim();
  if (s.length <= max) return s;
  return `${s.slice(0, max - 1).trimEnd()}…`;
}

/** "1,234" with thousands separators. */
export function formatNumber(n: number | null | undefined): string {
  if (n == null || Number.isNaN(n)) return "—";
  return n.toLocaleString();
}

/** Human duration from milliseconds, e.g. "1.5 s", "450 ms", "2 m 5 s". */
export function formatDuration(ms: number | null | undefined): string {
  if (ms == null || !Number.isFinite(ms)) return "—";
  if (ms < 1000) return `${Math.round(ms)} ms`;
  if (ms < 60000) return `${(ms / 1000).toFixed(1)} s`;
  const m = Math.floor(ms / 60000);
  const s = Math.round((ms % 60000) / 1000);
  return s > 0 ? `${m} m ${s} s` : `${m} m`;
}

/** Join a string array into a readable inline list, or "—" when empty. */
export function joinList(items: string[] | null | undefined): string {
  if (!items || items.length === 0) return "—";
  return items.join(", ");
}
