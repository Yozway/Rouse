import { signal } from '@preact/signals';

export interface Toast { id: number; kind: 'ok' | 'error' | 'info'; text: string; action?: { label: string; run: () => void }; }
export const toasts = signal<Toast[]>([]);
let n = 0;

/** toast shows a short message. Errors stay until dismissed; others go after 4 s. */
export function toast(text: string, kind: Toast['kind'] = 'ok', action?: Toast['action']) {
  const t = { id: ++n, kind, text, action };
  toasts.value = [...toasts.value.slice(-3), t];
  if (kind !== 'error') setTimeout(() => dismiss(t.id), 4000);
}
export function dismiss(id: number) { toasts.value = toasts.value.filter((t) => t.id !== id); }
export function errorToast(e: unknown) {
  const m = e instanceof Error ? e.message : String(e);
  toast(m, 'error');
}
