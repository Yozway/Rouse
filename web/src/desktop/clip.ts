// Copy and paste between this computer and the one being controlled.
import type { Device } from '../api/types';
import { ApiError } from '../api/client';
import { filesConn, filesFetch, sendFile } from '../lib/session';

const norm = (s: string) => s.replace(/\r\n?/g, '\n');
const filesSig = (fs: File[]) => fs.map((f) => `${f.name}/${f.size}/${f.type}`).join('|');

type Key = { code: string; ctrlKey: boolean; metaKey: boolean; altKey: boolean; shiftKey: boolean };
export const isPasteKey = (e: Key) => !e.altKey && ((e.code === 'KeyV' && e.ctrlKey !== e.metaKey) || (e.code === 'Insert' && e.shiftKey && !e.ctrlKey && !e.metaKey));
export const isCopyKey = (e: Key) => !e.altKey && ((e.ctrlKey || e.metaKey) && (e.code === 'KeyC' || e.code === 'KeyX' || e.code === 'Insert'));

/**
 * Decides which clipboard a Ctrl+V on the remote screen means: the one on this computer or the one
 * over there. The last copy wins. A page can't watch the local clipboard, so a local copy is assumed
 * possible whenever this window lost focus, and is then compared with the last text both sides had.
 */
export class ClipSync {
  busy = false; // files are on their way
  input = 0; // counts key presses and clicks, to notice that the person moved on
  private local = true; // something new may have been copied on this computer
  private same: string | null = null; // text both clipboards had
  private copyAt = -Infinity;
  private ready = '';

  /** The remote clipboard is the newest one. */
  remoteCopied() { this.local = false; this.copyAt = -Infinity; }
  /** Ctrl+C was pressed on the remote; its new clipboard is reported a moment later. */
  copyPressed() { this.copyAt = performance.now(); }
  maybeLocal() { this.local = true; }
  synced(text: string) { this.same = norm(text); }
  useRemote() { return !this.local || performance.now() - this.copyAt < 1200; }
  isNew(text: string) {
    if (norm(text) !== this.same) return true;
    this.local = false;
    return false;
  }
  /** Files that finished sending after the person did something else wait for the next Ctrl+V. */
  setReady(fs: File[]) { this.ready = filesSig(fs); }
  takeReady(fs: File[]) { const r = this.ready === filesSig(fs); this.ready = ''; return r; }
}

/** writeLocal puts text on this computer's clipboard without moving the focus. */
export async function writeLocal(text: string): Promise<boolean> {
  try { await navigator.clipboard.writeText(text); return true; } catch { /* http, or not allowed */ }
  let ok = false;
  const put = (e: ClipboardEvent) => { e.preventDefault(); e.stopImmediatePropagation(); e.clipboardData?.setData('text/plain', text); ok = true; };
  document.addEventListener('copy', put, true);
  try { ok = document.execCommand('copy') && ok; } catch { ok = false; }
  document.removeEventListener('copy', put, true);
  return ok;
}

/** sendPasted uploads files to a new folder on the device. Returns their paths there, or null if cancelled. */
export async function sendPasted(d: Device, files: File[], active: () => boolean, progress: (pct: number) => void): Promise<string[] | null> {
  const newDir = async (fresh: boolean) => {
    const fc = await filesConn(d.id, fresh);
    if (fc.readOnly) throw new ApiError('files', `You can only view files on ${d.name}, not send them.`);
    return { fc, dir: (await filesFetch<{ path: string }>(fc, '/paste', { method: 'POST' })).path };
  };
  const { fc, dir } = await newDir(false).catch((e) => {
    if (e instanceof ApiError && e.status === 401) return newDir(true); // the files session expired
    if (e instanceof ApiError && (e.status === 404 || e.status === 405)) throw new ApiError('files', `Update Rouse on ${d.name} to paste files. Until then, use its Files tab.`);
    throw e;
  });
  const total = files.reduce((n, f) => n + f.size, 0) || 1;
  let sent = 0;
  const paths: string[] = [];
  for (const f of files) {
    const p = await sendFile(fc, dir, f, Math.random().toString(36).slice(2, 12), active, (done) => progress(((sent + done) / total) * 100));
    if (p == null) return null;
    paths.push(p); sent += f.size;
  }
  return paths;
}
