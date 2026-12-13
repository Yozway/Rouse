// Device actions shared by cards, the device page and menus.
import { signal } from '@preact/signals';
import { post } from '../api/client';
import { devices, on } from '../api/live';
import { toast, errorToast } from './toast';
import { askPIN } from './session';
import { ApiError } from '../api/client';
import { go } from './router';

/** wakeFail holds devices whose last wake timed out, so cards can show "Didn't wake up". */
export const wakeFail = signal<Record<string, boolean>>({});
export const whySheet = signal<string | null>(null);

on((t, d) => {
  if (t !== 'wake_result') return;
  const dev = devices.value[d.id];
  const name = dev?.name ?? 'Device';
  if (d.d.ok) {
    toast(`${name} is awake`, 'ok', { label: 'Take control', run: () => go(`/d/${d.id}/control`) });
    const n = { ...wakeFail.value }; delete n[d.id]; wakeFail.value = n;
  } else {
    wakeFail.value = { ...wakeFail.value, [d.id]: true };
    toast(`${name} didn't wake up`, 'error', { label: 'Why?', run: () => { whySheet.value = d.id; } });
  }
});

export async function wake(id: string) {
  navigator.vibrate?.(10);
  const n = { ...wakeFail.value }; delete n[id]; wakeFail.value = n;
  try {
    const r = await post<{ ok: boolean; already?: boolean; waker?: string }>(`/api/devices/${id}/wake`);
    if (r.already) toast(`${devices.value[id]?.name ?? 'It'} is already awake`, 'info');
    return r;
  } catch (e) { errorToast(e); return null; }
}

export async function power(id: string, op: string) {
  let pin = '';
  for (let i = 0; i < 3; i++) {
    try {
      await post(`/api/devices/${id}/power`, { op, pin });
      const name = devices.value[id]?.name ?? 'Device';
      toast({ lock: `${name} is locked`, sleep: `${name} is going to sleep`, restart: `${name} is restarting`, shutdown: `${name} is shutting down` }[op] ?? 'Done');
      return true;
    } catch (e) {
      if (e instanceof ApiError && (e.code === 'pin_required' || e.code === 'bad_pin') && !e.hint) {
        const p = await askPIN(e.code === 'bad_pin' ? e.message : undefined);
        if (p == null) return false;
        pin = p;
        continue;
      }
      if (e instanceof ApiError && e.code === 'offline') {
        const name = devices.value[id]?.name ?? 'This device';
        toast(`${name} is offline. Wake it first?`, 'info', { label: 'Wake', run: () => wake(id) });
        return false;
      }
      errorToast(e);
      return false;
    }
  }
  return false;
}

/** needsAwake shows the standard toast when an action needs the device online. */
export function needsAwake(id: string) {
  const d = devices.value[id];
  if (!d || d.status === 'online') return false;
  toast(`${d.name} is offline. Wake it first?`, 'info', { label: 'Wake', run: () => wake(id) });
  return true;
}
