export function formatSpeed(bytes: number) {
  if (bytes < 1024) return `${Math.round(bytes)} B/s`;
  if (bytes < 1024 * 1024) return `${Math.round(bytes / 1024)} KB/s`;
  return `${Math.round(bytes / (1024 * 1024))} MB/s`;
}

/** Byte count to human-readable string.
 *  Default: decimal units up to TB with 2 decimals (Subscription display).
 *  binary=true: KiB/MiB/GiB with 1 decimal + non-finite guard (Connections display).
 *  Both legacy outputs are kept exactly; the flag only selects which one. */
export function formatBytes(bytes: number, binary = false): string {
  if (binary) {
    if (!Number.isFinite(bytes) || bytes <= 0) return '0 B';
    const units = ['B', 'KiB', 'MiB', 'GiB'];
    let v = bytes;
    let i = 0;
    while (v >= 1024 && i < units.length - 1) { v /= 1024; i++; }
    return `${v >= 100 ? v.toFixed(0) : v.toFixed(1)} ${units[i]}`;
  }
  if (bytes <= 0) return '0 B';
  const units = ['B', 'KB', 'MB', 'GB', 'TB'];
  const i = Math.min(Math.floor(Math.log(bytes) / Math.log(1024)), units.length - 1);
  return `${(bytes / Math.pow(1024, i)).toFixed(i === 0 ? 0 : 2)} ${units[i]}`;
}

export function parseLatencyMs(latency: unknown) {
  if (typeof latency === 'number') return latency;
  if (typeof latency !== 'string') return 0;
  const match = latency.match(/^(\d+(?:\.\d+)?)\s*(ns|us|µs|ms|s)?$/i);
  if (!match) return 0;
  const value = parseFloat(match[1]);
  const unit = (match[2] || 'ms').toLowerCase();
  if (unit === 's') return value * 1000;
  if (unit === 'us' || unit === 'µs') return value / 1000;
  if (unit === 'ns') return value / 1000000;
  return value;
}

/** Fallback-preserving promise: desktop-only APIs reject on Android (Kotlin
 *  bridge stubs), so shared Promise.all init paths must never hard-fail. */
export function safePromise<T>(p: Promise<T>, fallback: T): Promise<T> {
  return p.catch(() => fallback);
}

export function extractErrorMessage(err: any): string {
  if (!err) return '';
  if (typeof err === 'string') return err;
  if (typeof err?.message === 'string' && err.message.trim()) return err.message;
  if (typeof err?.cause === 'string' && err.cause.trim()) return err.cause;
  if (typeof err?.cause?.message === 'string' && err.cause.message.trim()) return err.cause.message;
  try { return JSON.stringify(err); }
  catch { return String(err); }
}

// Backend wraps probe timeouts with a "timeout: ..." prefix (net.Error.Timeout
// classification) so the UI can show 超时 instead of a generic failure.
export function isTimeoutError(message: string): boolean {
  return /^timeout\b/i.test(message) || /\bi\/o timeout\b/i.test(message);
}

export function latencyColor(latency: number | null): 'success.main' | 'warning.main' | 'error.main' {
  if (latency === null) return 'error.main';
  if (latency < 300) return 'success.main';
  if (latency < 1000) return 'warning.main';
  return 'error.main';
}

// runWithConcurrency runs probe tasks with a bounded number of workers so a
// batch test cannot flood the backend. Each task owns its error handling;
// isCancelled lets callers stop scheduling new tasks (in-flight ones finish).
export async function runWithConcurrency(
  tasks: (() => Promise<void>)[],
  limit: number,
  isCancelled?: () => boolean,
): Promise<void> {
  let next = 0;
  const workers = Array.from({ length: Math.max(1, Math.min(limit, tasks.length)) }, async () => {
    while (next < tasks.length) {
      if (isCancelled?.()) return;
      const index = next++;
      await tasks[index]();
    }
  });
  await Promise.all(workers);
}

export function splitListInput(value: string) {
  return value.split(/[\n,;]+/).map(s => s.trim()).filter(Boolean);
}

export function joinListInput(items: string[] | undefined) {
  return (items || []).join('\n');
}

export function ipEntryAddress(entry: unknown): string {
  return String(entry ?? '').split('#')[0].trim();
}

export function uniqueIPEntries(entries: unknown[] | undefined): string[] {
  const seen = new Set<string>();
  const result: string[] = [];
  for (const entry of entries || []) {
    const address = ipEntryAddress(entry);
    if (!address || seen.has(address)) continue;
    seen.add(address);
    result.push(String(entry).trim());
  }
  return result;
}
