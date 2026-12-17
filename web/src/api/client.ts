// Small fetch wrapper: bearer token, JSON, friendly errors.
import { signal } from '@preact/signals';

const TOKEN_KEY = 'rouse.token';
/** No-Hub mode: every device runs Rouse; Tailscale signs you in. */
export const peerMode = signal(false);
export const token = signal<string>(localStorage.getItem(TOKEN_KEY) ?? '');
export function setToken(t: string) {
  token.value = t;
  if (t) localStorage.setItem(TOKEN_KEY, t); else localStorage.removeItem(TOKEN_KEY);
}

/** ApiError carries the Hub's {code, message, hint}. message is always human-readable. */
export class ApiError extends Error {
  constructor(public code: string, message: string, public hint = '', public status = 0) { super(message); }
}

/** Called when the Hub says our sign-in is gone. Set by the app. */
export let onSignedOut = () => {};
export function setSignedOutHandler(f: () => void) { onSignedOut = f; }

export const base = (import.meta.env.VITE_HUB as string | undefined) ?? '';

export async function api<T = unknown>(method: string, path: string, body?: unknown, signal?: AbortSignal): Promise<T> {
  const headers: Record<string, string> = {};
  if (token.value) headers.Authorization = 'Bearer ' + token.value;
  if (body !== undefined) headers['Content-Type'] = 'application/json';
  let res: Response;
  try {
    res = await fetch(base + path, { method, headers, body: body === undefined ? undefined : JSON.stringify(body), signal });
  } catch (e) {
    if ((e as Error).name === 'AbortError') throw e;
    throw new ApiError('network', "Couldn't reach your Hub.", 'Check that it is on and that this device is connected to Tailscale.');
  }
  return parse<T>(res);
}

export async function parse<T>(res: Response): Promise<T> {
  const text = await res.text();
  let data: any = null;
  try { data = text ? JSON.parse(text) : null; } catch { /* not JSON */ }
  if (!res.ok) {
    const e = data?.error;
    if (res.status === 401 && e?.code === 'auth') onSignedOut();
    throw new ApiError(e?.code ?? 'http_' + res.status, e?.message ?? `Something went wrong (${res.status}).`, e?.hint ?? '', res.status);
  }
  return data as T;
}

export const get = <T,>(p: string, s?: AbortSignal) => api<T>('GET', p, undefined, s);
export const post = <T,>(p: string, b?: unknown) => api<T>('POST', p, b ?? {});
export const patch = <T,>(p: string, b: unknown) => api<T>('PATCH', p, b);
export const del = <T,>(p: string) => api<T>('DELETE', p);

/** wsURL turns a path on the Hub into a ws:// or wss:// URL. */
export function wsURL(path: string) {
  const u = new URL(base + path, location.href);
  u.protocol = u.protocol === 'https:' ? 'wss:' : 'ws:';
  return u.toString();
}

/** browserName guesses a friendly name for this browser ("iPhone · Safari"). */
export function browserName() {
  const ua = navigator.userAgent;
  const dev = /iPhone/.test(ua) ? 'iPhone' : /iPad/.test(ua) ? 'iPad' : /Android/.test(ua) ? 'Android' : /Mac OS X/.test(ua) ? 'Mac' : /Windows/.test(ua) ? 'Windows' : /Linux/.test(ua) ? 'Linux' : 'Browser';
  const br = /Edg\//.test(ua) ? 'Edge' : /Firefox\//.test(ua) ? 'Firefox' : /Chrome\//.test(ua) ? 'Chrome' : /Safari\//.test(ua) ? 'Safari' : 'Browser';
  return `${dev} · ${br}`;
}
