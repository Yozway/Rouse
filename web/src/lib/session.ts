// Opening a remote session: ask the Hub for a ticket, then connect directly
// to the device when it is reachable (fast path) or through the Hub (relay).
import { signal } from '@preact/signals';
import { post, base, token, wsURL, ApiError } from '../api/client';
import type { SessionTicket } from '../api/types';

/** pinPrompt is set when the Hub asks for a PIN; the app shows a sheet and resolves it. */
export const pinPrompt = signal<{ resolve: (pin: string | null) => void; error?: string } | null>(null);

export function askPIN(error?: string) {
  return new Promise<string | null>((resolve) => { pinPrompt.value = { resolve, error }; });
}

/** ticket asks for a session ticket, prompting for the PIN when needed. */
export async function ticket(deviceId: string, kind: 'desktop' | 'terminal' | 'files', readOnly = false): Promise<SessionTicket> {
  let pin = '';
  for (let i = 0; i < 4; i++) {
    try {
      return await post<SessionTicket>(`/api/devices/${deviceId}/sessions`, { kind, readOnly, pin });
    } catch (e) {
      if (e instanceof ApiError && (e.code === 'pin_required' || e.code === 'bad_pin') && e.hint === '') {
        const p = await askPIN(e.code === 'bad_pin' ? e.message : undefined);
        if (p == null) throw new ApiError('cancelled', 'Cancelled.');
        pin = p;
        continue;
      }
      throw e;
    }
  }
  throw new ApiError('bad_pin', 'Too many wrong PINs. Try again in a minute.');
}

const directOK = new Map<string, { url: string; at: number }>();

/** probeDirect returns the first device address that answers within 1.5 s, or "". */
export async function probeDirect(deviceId: string, urls: string[]): Promise<string> {
  if (!urls.length || location.protocol === 'https:') return '';
  const c = directOK.get(deviceId);
  if (c && Date.now() - c.at < 60000) return c.url;
  const ac = new AbortController();
  const t = setTimeout(() => ac.abort(), 1500);
  try {
    const url = await Promise.any(urls.map(async (u) => {
      const r = await fetch(u + '/api/agent/hello', { signal: ac.signal, mode: 'cors' });
      if (!r.ok) throw new Error('bad');
      return u;
    }));
    directOK.set(deviceId, { url, at: Date.now() });
    return url;
  } catch { return ''; } finally { clearTimeout(t); ac.abort(); }
}

/** openWS opens a terminal or desktop socket. Returns the socket and whether it is direct. */
export async function openWS(deviceId: string, kind: 'desktop' | 'terminal', extra = '', readOnly = false) {
  const t = await ticket(deviceId, kind, readOnly);
  const path = kind === 'desktop' ? 'desktop' : 'term';
  const direct = t.self ? '' : await probeDirect(deviceId, t.direct);
  const q = `?ticket=${encodeURIComponent(t.ticket)}${extra}`;
  const url = direct ? direct.replace(/^http/, 'ws') + `/api/agent/${path}` + q : wsURL(`${t.tunnel}/${path}`) + q;
  const ws = new WebSocket(url);
  ws.binaryType = 'arraybuffer';
  return { ws, direct: !!direct };
}

/** Files: one session token per device, reused for 25 minutes. */
export interface FilesConn { base: string; session: string; readOnly: boolean; direct: boolean; }
const filesCache = new Map<string, FilesConn & { at: number }>();
export async function filesConn(deviceId: string, fresh = false): Promise<FilesConn> {
  const c = filesCache.get(deviceId);
  if (!fresh && c && Date.now() - c.at < 25 * 60000) return c;
  const t = await ticket(deviceId, 'files');
  const direct = t.self ? '' : await probeDirect(deviceId, t.direct);
  const b = direct ? direct + '/api/agent/files' : base + `${t.tunnel}/files`;
  const sessURL = direct ? b + '/session' : b + '/session?access_token=' + encodeURIComponent(token.value);
  const res = await fetch(sessURL, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ ticket: t.ticket }) });
  const j = await res.json().catch(() => null);
  if (!res.ok) throw new ApiError(j?.error?.code ?? 'files', j?.error?.message ?? "Couldn't open files.", j?.error?.hint ?? '');
  const fc = { base: b, session: j.token, readOnly: j.readOnly, direct: !!direct, at: Date.now() };
  filesCache.set(deviceId, fc);
  return fc;
}
export function dropFiles(deviceId: string) { filesCache.delete(deviceId); }

/** Through the Hub relay, the Hub token travels as access_token (the Hub strips it) and
 * the agent's files session goes in Authorization. Direct, only the files session is sent. */
export function filesURL(fc: FilesConn, path: string, q: Record<string, string> = {}, forLink = false) {
  const u = new URL(fc.base + path, location.href);
  for (const [k, v] of Object.entries(q)) u.searchParams.set(k, v);
  if (!fc.direct) u.searchParams.set('access_token', token.value);
  if (forLink) u.searchParams.set('session', fc.session);
  return u.toString();
}
export async function filesFetch<T>(fc: FilesConn, path: string, init: RequestInit = {}, q: Record<string, string> = {}): Promise<T> {
  const res = await fetch(filesURL(fc, path, q), { ...init, headers: { ...(init.headers as any), Authorization: 'Session ' + fc.session } });
  const j = await res.json().catch(() => null);
  if (!res.ok) throw new ApiError(j?.error?.code ?? 'files', j?.error?.message ?? `Files error (${res.status}).`, j?.error?.hint ?? '', res.status);
  return j as T;
}

const CHUNK = 4 << 20;
/** sendFile uploads one file in chunks, resuming upload `id` where it stopped. Returns the path it was
 * saved at, or null if `active` turned false before the end. */
export async function sendFile(fc: FilesConn, dir: string, file: File, id: string, active: () => boolean, progress: (done: number) => void): Promise<string | null> {
  const q = { path: dir, name: file.name, id };
  let off = (await filesFetch<{ offset: number }>(fc, '/upload', {}, q)).offset;
  for (;;) {
    if (!active()) return null;
    const chunk = file.slice(off, Math.min(file.size, off + CHUNK));
    const r = await filesFetch<{ offset: number; done?: boolean; path?: string }>(fc, '/upload', { method: 'POST', body: chunk, headers: { 'Upload-Offset': String(off), 'Upload-Length': String(file.size), 'Content-Type': 'application/octet-stream' } }, q);
    progress(r.offset);
    if (r.done) return r.path ?? '';
    if (r.offset <= off) throw new ApiError('files', `Couldn't send ${file.name}.`);
    off = r.offset;
  }
}
