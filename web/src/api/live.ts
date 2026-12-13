// Live store: one WebSocket to /api/live keeps devices, metrics and events fresh.
import { signal, computed, batch } from '@preact/signals';
import { token, wsURL, setToken } from './client';
import type { Activity, AlertEvent, Device, Message, Metrics, ScriptRun, User } from './types';

export const devices = signal<Record<string, Device>>({});
export const me = signal<User | null>(null);
export const loaded = signal(false);
/** 'connecting' | 'open' | 'down' (Hub unreachable for a while). */
export const link = signal<'connecting' | 'open' | 'down'>('connecting');
export const retryIn = signal(0);

export const deviceList = computed(() => {
  const order: Record<string, number> = { online: 0, waking: 1, asleep: 2, offline: 3 };
  return Object.values(devices.value).sort((a, b) =>
    (a.isHub ? -1 : 0) - (b.isHub ? -1 : 0) || Number(a.wakeOnly) - Number(b.wakeOnly) ||
    order[a.status] - order[b.status] || a.name.localeCompare(b.name));
});

type Listener = (t: string, d: any) => void;
const listeners = new Set<Listener>();
/** on subscribes to live events (activity, alert, message, wake_result, script_run, enroll_completed, agent_event). */
export function on(f: Listener) { listeners.add(f); return () => { listeners.delete(f); }; }

let ws: WebSocket | null = null;
let watchIds: string[] = [];
let timer = 0;
let failures = 0;
let stopped = true;

/** watch asks the Hub for fast (2 s) metrics from these devices. */
export function watch(ids: string[]) {
  watchIds = ids;
  if (ws?.readyState === WebSocket.OPEN) ws.send(JSON.stringify({ t: 'watch', ids }));
}

export function startLive() {
  stopped = false;
  connect();
}
export function stopLive() {
  stopped = true;
  clearTimeout(timer);
  ws?.close();
  ws = null;
  batch(() => { devices.value = {}; me.value = null; loaded.value = false; });
}
export function reconnectNow() { clearTimeout(timer); failures = 0; connect(); }

function connect() {
  if (stopped || !token.value) return;
  ws?.close();
  const s = new WebSocket(wsURL('/api/live'));
  ws = s;
  link.value = failures > 2 ? 'down' : 'connecting';
  s.onopen = () => s.send(JSON.stringify({ t: 'auth', token: token.value }));
  s.onmessage = (ev) => {
    let m: { t: string; d: any };
    try { m = JSON.parse(ev.data); } catch { return; }
    handle(m.t, m.d);
  };
  s.onclose = () => {
    if (ws !== s) return;
    ws = null;
    if (stopped) return;
    failures++;
    if (failures > 2) link.value = 'down';
    const wait = Math.min(5, failures) * 1000;
    retryIn.value = Math.round(wait / 1000);
    timer = window.setTimeout(connect, wait);
  };
}

function handle(t: string, d: any) {
  switch (t) {
    case 'hello': {
      const map: Record<string, Device> = {};
      for (const x of (d.devices ?? []) as Device[]) map[x.id] = x;
      batch(() => { devices.value = map; me.value = d.user; loaded.value = true; link.value = 'open'; });
      failures = 0;
      if (watchIds.length) watch(watchIds);
      break;
    }
    case 'device': {
      const dv = d as Device;
      devices.value = { ...devices.value, [dv.id]: dv };
      break;
    }
    case 'device_removed': {
      const n = { ...devices.value };
      delete n[d.id];
      devices.value = n;
      break;
    }
    case 'metrics': {
      const cur = devices.value[d.id];
      if (cur) devices.value = { ...devices.value, [d.id]: { ...cur, metrics: d.m as Metrics } };
      break;
    }
    case 'signed_out':
      stopped = true;
      setToken('');
      location.hash = '#/login';
      break;
  }
  for (const f of listeners) f(t, d);
}

export type LiveEvent =
  | { t: 'activity'; d: Activity }
  | { t: 'alert'; d: { id: string; d: AlertEvent } }
  | { t: 'message'; d: { id: string; d: Message } }
  | { t: 'wake_result'; d: { id: string; d: { ok: boolean; seconds: number } } }
  | { t: 'script_run'; d: ScriptRun };
