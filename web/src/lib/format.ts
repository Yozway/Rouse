// Formatting helpers (docs/plan/03 §7 microcopy rules).
import type { UpdateInfo } from '../api/types';
import { unitF } from './theme';

export function bytes(n: number | null | undefined, digits = 1) {
  if (n == null || !isFinite(n)) return '—';
  const u = ['B', 'KB', 'MB', 'GB', 'TB', 'PB'];
  let i = 0;
  while (n >= 1000 && i < u.length - 1) { n /= 1000; i++; }
  return `${n >= 100 || i === 0 ? Math.round(n) : n.toFixed(digits)} ${u[i]}`;
}
export function rate(bps: number | null | undefined) { return bps == null ? '—' : bytes(bps) + '/s'; }
export function pct(v: number | null | undefined) {
  if (v == null || !isFinite(v)) return '—';
  return (v < 10 && v > 0 ? v.toFixed(1) : Math.round(v)) + '%';
}
export function temp(c: number | null | undefined) {
  if (c == null) return '—';
  return unitF.value ? `${Math.round(c * 9 / 5 + 32)} °F` : `${Math.round(c)} °C`;
}
export function tempWord(c: number | null | undefined) {
  if (c == null) return '';
  return c < 70 ? 'cool' : c <= 85 ? 'warm' : 'hot';
}
export function loadWord(p: number | null | undefined) {
  if (p == null) return '';
  return p < 30 ? 'idle' : p < 70 ? 'busy' : p < 90 ? 'working hard' : 'maxed out';
}
export function level(p: number | null | undefined) { return p == null ? '' : p >= 95 ? 'crit' : p >= 80 ? 'warn' : ''; }

export function ago(ms: number | null | undefined, now = Date.now()) {
  if (!ms) return 'never';
  const s = Math.max(0, Math.round((now - ms) / 1000));
  if (s < 45) return 'just now';
  const m = Math.round(s / 60);
  if (m < 60) return `${m} min ago`;
  const h = Math.round(m / 60);
  if (h < 24) return `${h} h ago`;
  const d = Math.round(h / 24);
  if (d < 30) return `${d} ${d === 1 ? 'day' : 'days'} ago`;
  return new Date(ms).toLocaleDateString();
}
export function until(ms: number, now = Date.now()) {
  const s = Math.max(0, Math.round((ms - now) / 1000));
  return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`;
}
export function duration(sec: number) {
  if (sec < 60) return `${Math.round(sec)} s`;
  const m = Math.floor(sec / 60);
  if (m < 60) return `${m} min`;
  const h = Math.floor(m / 60);
  if (h < 48) return `${h} h ${m % 60} min`;
  return `${Math.floor(h / 24)} days`;
}
export const abs = (ms: number) => new Date(ms).toLocaleString();
export const clock = (ms: number) => new Date(ms).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' });
export function dayLabel(ms: number) {
  const d = new Date(ms), t = new Date();
  const y = new Date(); y.setDate(t.getDate() - 1);
  if (d.toDateString() === t.toDateString()) return 'Today';
  if (d.toDateString() === y.toDateString()) return 'Yesterday';
  return d.toLocaleDateString([], { weekday: 'long', month: 'short', day: 'numeric' });
}
export function groupByDay<T extends { ts: number }>(xs: T[]) {
  const out: { label: string; items: T[] }[] = [];
  for (const x of xs) {
    const l = dayLabel(x.ts);
    if (out.length && out[out.length - 1].label === l) out[out.length - 1].items.push(x);
    else out.push({ label: l, items: [x] });
  }
  return out;
}
export function formatCode(s: string) {
  const c = s.toUpperCase().replace(/[^0-9A-Z]/g, '').slice(0, 10);
  return [c.slice(0, 4), c.slice(4, 8), c.slice(8)].filter(Boolean).join('-');
}
export function formatMAC(s: string) {
  const c = s.toUpperCase().replace(/[^0-9A-F]/g, '').slice(0, 12);
  return c.match(/.{1,2}/g)?.join(':') ?? '';
}
export function plural(n: number, one: string, many = one + 's') { return `${n} ${n === 1 ? one : many}`; }

/** What to say about updates when this device isn't behind (or we couldn't tell). */
export function updateNote(u: UpdateInfo | null) {
  if (!u) return 'Checking for updates…';
  if (u.enabled === false) return 'Update checks are off (Settings → This device).';
  if (!u.latest) return u.error ? `Couldn't check for updates: ${u.error}. Rouse tries again in a few minutes.` : 'Checking for updates…';
  if (u.error) return `Up to date as of the last successful check. The latest check failed: ${u.error}.`;
  return 'Up to date.';
}
