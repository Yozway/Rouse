// Remote desktop viewer (03 §6.6). Full-screen stage, floating toolbar, phone trackpad/touch modes.
import { useEffect, useRef, useState } from 'preact/hooks';
import { X, Monitor, Gauge, Keyboard, Maximize, Minimize, Clipboard, ChartLine, Command, MousePointer2, Hand, ArrowLeft, Circle, Square, RotateCcw, Lock, Check, Mic, Send, ChevronDown, ChevronUp, PanelTop, PanelBottom, Activity } from 'lucide-preact';
import type { Device, Monitor as Mon } from '../api/types';
import { R, has } from '../api/types';
import { openWS } from '../lib/session';
import { JpegDecoder, H264Decoder, h264Supported } from './decoder';
import { ClipSync, writeLocal, sendPasted, isPasteKey, isCopyKey } from './clip';
import { Button, Spinner, Menu, Sheet } from '../ui/kit';
import { go } from '../lib/router';
import { toast } from '../lib/toast';
import { duration, bytes, rate, pct, temp, level } from '../lib/format';

type Phase = 'ticket' | 'connecting' | 'consent' | 'video' | 'live' | 'ended' | 'error';
const qualities: [string, string][] = [['auto', 'Auto'], ['sharp', 'Sharp'], ['smooth', 'Smooth'], ['saver', 'Data saver']];
const isTouch = () => matchMedia('(pointer: coarse)').matches;

export function Viewer({ d }: { d: Device }) {
  const canvas = useRef<HTMLCanvasElement>(null);
  const screen = useRef<HTMLDivElement>(null);
  const ws = useRef<WebSocket | null>(null);
  const hidden = useRef<HTMLInputElement>(null);
  const [phase, setPhase] = useState<Phase>('ticket');
  const [err, setErr] = useState('');
  const [size, setSize] = useState<[number, number]>([0, 0]);
  const [box, setBox] = useState<[number, number]>([0, 0]); // space available for the picture
  const sizeRef = useRef<[number, number]>([0, 0]);
  const [mons, setMons] = useState<Mon[]>([]);
  const [mon, setMon] = useState(0);
  const [quality, setQuality] = useState(localStorage.getItem('rouse.quality') || 'auto');
  const [codec, setCodec] = useState('');
  const [encoder, setEncoder] = useState('');
  const [direct, setDirect] = useState(false);
  const [stats, setStats] = useState({ fps: 0, kbps: 0, rtt: 0 });
  const [showStats, setShowStats] = useState(false);
  // Device health overlay (live CPU, memory, temperatures…). On by default, remembered per browser.
  const [health, setHealth] = useState(localStorage.getItem('rouse.health') !== 'off');
  const toggleHealth = () => { const v = !health; setHealth(v); localStorage.setItem('rouse.health', v ? 'on' : 'off'); };
  const hud = useRef<HTMLDivElement>(null);
  const [bar, setBar] = useState(true);
  const [dock, setDock] = useState<'top' | 'bottom'>(localStorage.getItem('rouse.dock') === 'bottom' ? 'bottom' : 'top');
  const [full, setFull] = useState(false);
  const [mode, setMode] = useState<'trackpad' | 'touch'>(d.platform === 'android' ? 'touch' : 'trackpad');
  const [readOnly, setReadOnly] = useState(!has(d.rights, R.Control));
  const [remoteClip, setRemoteClip] = useState('');
  const [started, setStarted] = useState(0);
  const [n, setN] = useState(0);
  const [cursor, setCursor] = useState({ x: 0.5, y: 0.5 });
  const [zoom, setZoom] = useState({ s: 1, x: 0, y: 0 });
  // Read by the input handlers, so a zoom change doesn't re-attach them mid-gesture (that dropped the touch).
  const zoomRef = useRef(zoom);
  zoomRef.current = zoom;
  const [kbLocked, setKbLocked] = useState(false);
  const [dictate, setDictate] = useState(false);
  const clip = useRef(new ClipSync());
  const clipFiles = useRef(false); // the device can put files on its clipboard
  const clipAck = useRef<((ok: boolean) => void) | null>(null);
  const [xfer, setXfer] = useState<{ label: string; pct: number; cancel: () => void } | null>(null);
  const android = d.platform === 'android';
  const touch = isTouch();
  const ackT = useRef(new Map<number, number>());

  const send = (m: object) => { const w = ws.current; if (w?.readyState === WebSocket.OPEN) w.send(JSON.stringify(m)); };

  // Connect.
  useEffect(() => {
    let closed = false;
    let dec: JpegDecoder | H264Decoder | null = null;
    let bytes = 0, frames = 0;
    setPhase('ticket'); setErr('');
    const wantCodec = h264Supported() && (d.capabilities?.codecs ?? []).includes('h264') ? 'h264' : 'jpeg';
    const statT = setInterval(() => { setStats((s) => ({ ...s, fps: frames / 2, kbps: (bytes * 8) / 2000 })); frames = 0; bytes = 0; }, 2000);
    const consentT = setTimeout(() => { if (!closed) setPhase((p) => (p === 'connecting' ? 'consent' : p)); }, 1500);
    openWS(d.id, 'desktop', '', readOnly).then(({ ws: s, direct }) => {
      if (closed) { s.close(); return; }
      ws.current = s; setDirect(direct); setPhase('connecting');
      const ctx = () => canvas.current!.getContext('2d', { alpha: false })!;
      const sink = {
        get ctx() { return ctx(); },
        ack: (seq: number) => { s.readyState === 1 && s.send(JSON.stringify({ t: 'ack', seq })); const t0 = ackT.current.get(seq); if (t0) { ackT.current.delete(seq); setStats((x) => ({ ...x, rtt: Math.round(performance.now() - t0) })); } },
        onFrame: () => { frames++; },
        onError: (m: string) => { if (wantCodec === 'h264') { send({ t: 'start', mon, quality, codec: 'jpeg', maxW: maxW() }); } else setErr(m); },
      };
      s.onopen = () => s.send(JSON.stringify({ t: 'start', mon, quality, codec: wantCodec, maxW: maxW() }));
      s.onmessage = (ev) => {
        if (typeof ev.data !== 'string') {
          bytes += ev.data.byteLength;
          const t = new Uint8Array(ev.data, 0, 1)[0];
          if (t === 2 || t === 3) { const seq = new DataView(ev.data).getUint32(t === 2 ? 1 : 2); if (ackT.current.size < 50) ackT.current.set(seq, performance.now()); }
          dec?.push(ev.data);
          return;
        }
        let m: any;
        try { m = JSON.parse(ev.data); } catch { return; }
        switch (m.t) {
          case 'hello': {
            setMons(m.monitors ?? []); setMon(m.mon ?? 0); setCodec(m.codec); setEncoder(m.encoder ?? ''); setReadOnly(!!m.readOnly); clipFiles.current = !!m.clipFiles;
            resize(m.w, m.h);
            dec?.close();
            dec = m.codec === 'h264' ? new H264Decoder(sink, () => sizeRef.current) : new JpegDecoder(sink);
            setPhase('live'); setStarted((x) => x || Date.now());
            screen.current?.focus();
            break;
          }
          case 'size': resize(m.w, m.h); break;
          case 'codec': dec?.close(); dec = new JpegDecoder(sink); setCodec('jpeg'); break;
          case 'clip': setRemoteClip(m.text); clip.current.remoteCopied(); writeLocal(m.text).then((ok) => { if (ok) clip.current.synced(m.text); }); break;
          case 'clipchg': clip.current.remoteCopied(); break;
          case 'clipfiles': clipAck.current?.(!!m.ok); clipAck.current = null; break;
          case 'stats': break;
          case 'error': setErr(m.message); setPhase('error'); break;
        }
      };
      s.onclose = () => { if (!closed) setPhase((p) => (p === 'error' ? p : p === 'live' ? 'ended' : (setErr((e) => e || 'The connection closed before the session started.'), 'error'))); };
    }).catch((e) => { if (!closed) { setErr(e.code === 'cancelled' ? 'Cancelled.' : e.message); setPhase('error'); } });
    return () => { closed = true; clearInterval(statT); clearTimeout(consentT); ws.current?.close(); ws.current = null; dec?.close(); };
  }, [d.id, n]);

  // Ask for no more pixels than this screen can show (less work for the PC); never above 2560.
  const maxW = () => Math.min(2560, Math.round(Math.max(screen.current?.clientWidth ?? innerWidth, 1280) * Math.min(2, devicePixelRatio || 1)));
  const resize = (w: number, h: number) => {
    sizeRef.current = [w, h]; setSize([w, h]);
    const c = canvas.current!;
    if (c.width !== w || c.height !== h) { c.width = w; c.height = h; }
  };

  // Fit the whole picture in the available space (CSS max-height doesn't work
  // inside the flex stage, which cut off the bottom in landscape).
  useEffect(() => {
    const el = screen.current;
    if (!el) return;
    const ro = new ResizeObserver(() => setBox([el.clientWidth, el.clientHeight]));
    ro.observe(el);
    return () => ro.disconnect();
  }, []);

  // Toolbar: shown for 2 s at start, then tucked into a small handle. Only the handle reveals it, so the
  // remote's own top edge (browser tabs, title bars) stays clickable. It hides again after the pointer leaves.
  const barT = useRef(0);
  const tb = useRef<HTMLDivElement>(null);
  const hideBarSoon = (ms = 1200) => {
    clearTimeout(barT.current);
    barT.current = window.setTimeout(() => {
      if (tb.current?.querySelector('[aria-expanded="true"]')) return hideBarSoon(); // a menu is open
      setBar(false);
    }, ms);
  };
  const showBar = () => { clearTimeout(barT.current); setBar(true); };
  // From the handle: hides again unless the pointer moves onto the bar (which cancels this).
  const peekBar = () => { setBar(true); hideBarSoon(2500); };
  useEffect(() => {
    if (phase !== 'live' || touch) return;
    setBar(true); hideBarSoon(2000);
    return () => clearTimeout(barT.current);
  }, [phase]);

  // The overlay lets clicks through; it also fades when the pointer comes near so it never hides the remote.
  useEffect(() => {
    if (phase !== 'live' || touch) return;
    const mv = (e: PointerEvent) => {
      const el = hud.current;
      if (!el) return;
      const r = el.getBoundingClientRect(), m = 24;
      el.classList.toggle('faded', e.clientX > r.left - m && e.clientX < r.right + m && e.clientY > r.top - m && e.clientY < r.bottom + m);
    };
    window.addEventListener('pointermove', mv);
    return () => window.removeEventListener('pointermove', mv);
  }, [phase]);

  // Full screen state.
  useEffect(() => {
    const f = () => { setFull(!!document.fullscreenElement); if (!document.fullscreenElement) { (navigator as any).keyboard?.unlock?.(); setKbLocked(false); } };
    document.addEventListener('fullscreenchange', f);
    return () => document.removeEventListener('fullscreenchange', f);
  }, []);

  // Keyboard: physical keys go to the remote while the screen has focus. Ctrl+Alt+Shift exits.
  useEffect(() => {
    const el = screen.current;
    if (!el || phase !== 'live' || readOnly) return;
    const held = new Set<string>();
    const kd = (e: KeyboardEvent) => {
      if (e.target === hidden.current) return;
      if (e.ctrlKey && e.altKey && e.shiftKey) { release(); el.blur(); toast('Keyboard released', 'info'); return; }
      clip.current.input++;
      if (isPasteKey(e)) {
        const k = { code: e.code, meta: e.metaKey };
        if (e.repeat || clip.current.useRemote()) { e.preventDefault(); if (!pasteT) pressPaste(k); return; }
        // Not prevented: the browser answers with a "paste" event that carries this computer's
        // clipboard. That works without permission prompts, also on plain http.
        pasteKey = k; pasteT = window.setTimeout(() => { pasteT = 0; pasteKey = null; pressPaste(k); }, 300);
        return;
      }
      if (isCopyKey(e)) clip.current.copyPressed();
      e.preventDefault();
      if (android) { if (e.key.length === 1) send({ t: 'text', s: e.key }); else send({ t: 'kd', code: e.code }); return; }
      held.add(e.code); send({ t: 'kd', code: e.code });
    };
    const ku = (e: KeyboardEvent) => { if (e.target === hidden.current || android) return; e.preventDefault(); held.delete(e.code); send({ t: 'ku', code: e.code }); };
    const release = () => { for (const c of held) send({ t: 'ku', code: c }); held.clear(); };
    // Presses the paste shortcut on the remote: Cmd on a Mac, Ctrl elsewhere, whatever this keyboard uses.
    const pressPaste = (k: { code: string; meta: boolean } | null) => {
      if (android) return;
      const mac = d.platform === 'darwin';
      const want = mac ? 'Meta' : 'Control', other = mac ? 'Control' : 'Meta';
      if (k && k.code !== 'KeyV' && !mac) { key(k.code); return; } // Shift+Insert, Shift is already down
      const down = held.has(want + 'Left') || held.has(want + 'Right');
      if (!down) send({ t: 'kd', code: want + 'Left' });
      for (const s of ['Left', 'Right']) if (held.delete(other + s)) send({ t: 'ku', code: other + s });
      key('KeyV');
      if (!down) send({ t: 'ku', code: want + 'Left' });
    };
    let pasteKey: { code: string; meta: boolean } | null = null, pasteT = 0, gone = false;
    const onPaste = async (e: ClipboardEvent) => {
      const k = pasteKey;
      if (!k || !e.clipboardData) return; // typed into a text box, or not ours
      e.preventDefault(); clearTimeout(pasteT); pasteT = 0; pasteKey = null;
      const c = clip.current;
      const text = e.clipboardData.getData('text/plain');
      if (text) {
        if (android) { send({ t: 'clip', text }); send({ t: 'text', s: text }); return; }
        if (!c.isNew(text)) { pressPaste(k); return; }
        if (new Blob([text]).size >= 1 << 20) { toast('That text is too long to paste (over 1 MB). Send it as a file instead.', 'error'); return; }
        send({ t: 'clip', text }); c.synced(text); c.remoteCopied(); pressPaste(k);
        return;
      }
      const items = Array.from(e.clipboardData.items);
      const folder = items.some((i) => i.webkitGetAsEntry?.()?.isDirectory);
      const files = Array.from(e.clipboardData.files); // only readable during this event
      if (folder) { toast("Folders can't be pasted. Zip the folder first, or copy the files inside it.", 'info'); return; }
      if (!files.length) { pressPaste(k); return; }
      if (c.takeReady(files)) { pressPaste(k); return; }
      if (c.busy) { toast('Still sending the last files.', 'info'); return; }
      if (!has(d.rights, R.Files)) { toast(`You don't have permission to send files to ${d.name}.`, 'error'); return; }
      let on = true;
      c.busy = true;
      const label = files.length === 1 ? files[0].name : `${files.length} files`;
      const show = (p: number) => { if (on && !gone) setXfer({ label, pct: p, cancel: () => { on = false; setXfer(null); } }); };
      show(0);
      const before = c.input;
      try {
        const paths = await sendPasted(d, files, () => on && !gone, show);
        if (!paths || gone) return;
        const ok = clipFiles.current && await new Promise<boolean>((res) => {
          clipAck.current = res; setTimeout(() => res(false), 10_000);
          send({ t: 'clipfiles', paths });
        });
        if (gone) return;
        if (!ok) { toast(`Sent ${label}. Look in Downloads › Rouse on ${d.name}.`); return; }
        // This computer still has the newest copy: pasting again sends the files again, because
        // pasting into a folder moves them there.
        if (c.input === before) pressPaste(null);
        else { c.setReady(files); toast(`Sent ${label}. Press Ctrl+V to paste on ${d.name}.`); }
      } catch (x) { if (on && !gone && (x as { code?: string }).code !== 'cancelled') toast((x as Error).message, 'error'); }
      finally { c.busy = false; if (!gone) { setXfer(null); if (document.activeElement === document.body) el.focus(); } }
    };
    const click = () => { clip.current.input++; };
    const away = () => clip.current.maybeLocal(); // they may copy something in another window
    document.addEventListener('paste', onPaste); el.addEventListener('pointerdown', click); window.addEventListener('blur', away);
    el.addEventListener('keydown', kd); el.addEventListener('keyup', ku); el.addEventListener('blur', release);
    return () => { gone = true; clearTimeout(pasteT); document.removeEventListener('paste', onPaste); el.removeEventListener('pointerdown', click); window.removeEventListener('blur', away); release(); el.removeEventListener('keydown', kd); el.removeEventListener('keyup', ku); el.removeEventListener('blur', release); };
  }, [phase, readOnly]);

  // Pointer input.
  useEffect(() => {
    const cv = canvas.current;
    // On phones the whole dark area around the picture works as a touchpad,
    // not just the picture itself; with a mouse only the picture takes input.
    const el = touch ? screen.current : cv;
    if (!el || !cv || phase !== 'live' || readOnly) return;
    const norm = (e: { clientX: number; clientY: number }) => {
      const r = cv.getBoundingClientRect();
      return { x: Math.max(0, Math.min(1, (e.clientX - r.left) / r.width)), y: Math.max(0, Math.min(1, (e.clientY - r.top) / r.height)) };
    };
    let pending: { x: number; y: number } | null = null, raf = 0;
    const flush = () => { raf = 0; if (pending) { send({ t: 'mm', ...pending }); pending = null; } };
    const move = (p: { x: number; y: number }) => { pending = p; if (!raf) raf = requestAnimationFrame(flush); };
    const cleanup: (() => void)[] = [];
    const on = <K extends keyof HTMLElementEventMap>(t: K, f: (e: HTMLElementEventMap[K]) => void, o?: AddEventListenerOptions) => { el.addEventListener(t, f as any, o); cleanup.push(() => el.removeEventListener(t, f as any)); };

    if (!touch) {
      // Mouse: absolute.
      on('pointermove', (e) => { if (e.pointerType === 'mouse' || e.pointerType === 'pen') move(norm(e)); });
      on('pointerdown', (e) => { if (e.pointerType === 'touch') return; e.preventDefault(); screen.current?.focus(); flush(); send({ t: 'mm', ...norm(e) }); android ? null : send({ t: 'md', b: e.button }); el.setPointerCapture(e.pointerId); if (android) startA = { ...norm(e), t: performance.now() }; });
      on('pointerup', (e) => { if (e.pointerType === 'touch') return; e.preventDefault(); if (android && startA) { androidGesture(startA, norm(e)); startA = null; } else send({ t: 'mu', b: e.button }); });
      on('contextmenu', (e) => e.preventDefault());
      let acc = 0, accX = 0;
      on('wheel', (e) => {
        e.preventDefault();
        const k = e.deltaMode === 1 ? 33 : e.deltaMode === 2 ? 400 : 1;
        acc += e.deltaY * k; accX += e.deltaX * k;
        const dy = Math.trunc(acc / 100), dx = Math.trunc(accX / 100);
        if (dy || dx) { send({ t: 'wh', dx, dy }); acc -= dy * 100; accX -= dx * 100; }
      }, { passive: false });
    } else {
      // Touch: trackpad (relative) or touch (absolute) mode; Android targets get gestures.
      let pts = new Map<number, { x: number; y: number; sx: number; sy: number }>();
      // A two-finger gesture locks to scroll or pinch on its first clear movement, so scrolling
      // fingers that drift apart don't turn into a zoom (which used to swallow the scroll).
      let t0 = 0, moved = false, twoMoved = false, lastScrollY = 0, longT = 0, dragging = false, pinch0 = 0, zoom0 = zoomRef.current, mid0 = 0, two: 'none' | 'scroll' | 'pinch' = 'none';
      on('pointerdown', (e) => {
        if ((e.target as Element).closest?.('button, a, input, .scroll-strip')) return; // overlay controls keep working
        e.preventDefault(); el.setPointerCapture(e.pointerId);
        pts.set(e.pointerId, { x: e.clientX, y: e.clientY, sx: e.clientX, sy: e.clientY });
        if (pts.size === 1) {
          t0 = performance.now(); moved = false; twoMoved = false; dragging = false;
          if (mode === 'trackpad' && !android) longT = window.setTimeout(() => { if (!moved) { dragging = true; send({ t: 'md', b: 0 }); navigator.vibrate?.(10); } }, 450);
          if (mode === 'touch' && !android) { const p = norm(e); setCursor(p); send({ t: 'mm', ...p }); }
        }
        if (pts.size === 2) { clearTimeout(longT); const [a, b] = [...pts.values()]; pinch0 = Math.hypot(a.x - b.x, a.y - b.y); zoom0 = zoomRef.current; lastScrollY = mid0 = (a.y + b.y) / 2; two = 'none'; }
      });
      on('pointermove', (e) => {
        const p = pts.get(e.pointerId);
        if (!p) return;
        const dx = e.clientX - p.x, dy = e.clientY - p.y;
        p.x = e.clientX; p.y = e.clientY;
        if (Math.hypot(e.clientX - p.sx, e.clientY - p.sy) > 8) { moved = true; if (!dragging) clearTimeout(longT); }
        if (pts.size === 2) {
          const [a, b] = [...pts.values()];
          const dist = Math.hypot(a.x - b.x, a.y - b.y);
          const my = (a.y + b.y) / 2;
          if (two === 'none') {
            const pinchD = Math.abs(dist - pinch0), panD = Math.abs(my - mid0);
            if (pinchD > 40 && pinchD > panD * 1.5) two = 'pinch';
            else if (panD > 10) two = 'scroll';
          }
          if (two === 'pinch') { setZoom({ ...zoom0, s: Math.max(1, Math.min(4, zoom0.s * (dist / pinch0))) }); twoMoved = true; return; }
          if (two === 'scroll' && !android) {
            const notches = Math.trunc((my - lastScrollY) / 16);
            if (notches) { send({ t: 'wh', dx: 0, dy: -notches }); lastScrollY += notches * 16; twoMoved = true; }
          }
          return;
        }
        if (mode === 'trackpad' && !android) {
          const r = cv.getBoundingClientRect();
          setCursor((c) => { const n = { x: Math.max(0, Math.min(1, c.x + (dx * 1.6) / r.width)), y: Math.max(0, Math.min(1, c.y + (dy * 1.6) / r.height)) }; move(n); return n; });
        } else if (!android) { const n = norm(e); setCursor(n); move(n); }
      });
      const up = (e: PointerEvent) => {
        const p = pts.get(e.pointerId);
        if (!p) return;
        const count = pts.size;
        pts.delete(e.pointerId);
        clearTimeout(longT);
        const dt = performance.now() - t0;
        if (android && count === 1) { androidGesture({ ...norm({ clientX: p.sx, clientY: p.sy }), t: t0 }, norm(e)); return; }
        if (count === 2 && pts.size === 1 && !twoMoved && dt < 300) { send({ t: 'md', b: 2 }); send({ t: 'mu', b: 2 }); return; }
        if (pts.size > 0) return;
        if (dragging) { send({ t: 'mu', b: 0 }); dragging = false; return; }
        if (!moved && dt < 300 && count === 1) { flush(); send({ t: 'md', b: 0 }); send({ t: 'mu', b: 0 }); }
      };
      on('pointerup', up); on('pointercancel', up);
      cleanup.push(() => { pts = new Map(); });
    }
    let startA: { x: number; y: number; t: number } | null = null;
    function androidGesture(a: { x: number; y: number; t: number }, b: { x: number; y: number }) {
      const ms = performance.now() - a.t;
      const dist = Math.hypot(b.x - a.x, b.y - a.y);
      if (dist < 0.02) send(ms > 500 ? { t: 'long', x: a.x, y: a.y } : { t: 'tap', x: a.x, y: a.y });
      else send({ t: 'swipe', x: a.x, y: a.y, x2: b.x, y2: b.y, ms: Math.min(2000, Math.max(100, ms)) });
    }
    return () => { cleanup.forEach((f) => f()); cancelAnimationFrame(raf); };
  }, [phase, mode, readOnly, touch]);

  const end = () => { ws.current?.close(); setPhase('ended'); };
  const leave = () => { ws.current?.close(); if (document.fullscreenElement) document.exitFullscreen().catch(() => {}); go(`/d/${d.id}`); };
  const toggleFull = async () => {
    if (document.fullscreenElement) { await document.exitFullscreen().catch(() => {}); return; }
    await document.documentElement.requestFullscreen?.().catch(() => {});
    try { (window.screen as any).orientation?.lock?.('landscape').catch(() => {}); } catch { /* not supported */ }
  };
  const lockKeys = async () => {
    const kb = (navigator as any).keyboard;
    if (!kb?.lock) { toast('This browser can\'t capture system keys. Chrome and Edge can, in full screen.', 'info'); return; }
    if (!document.fullscreenElement) await document.documentElement.requestFullscreen().catch(() => {});
    await kb.lock(); setKbLocked(true); toast('System keys like Alt+Tab now go to ' + d.name, 'info');
  };
  const sendClip = async () => {
    try { const t = await navigator.clipboard.readText(); send({ t: 'clip', text: t }); clip.current.synced(t); clip.current.remoteCopied(); toast('Clipboard sent'); }
    catch {
      if (!touch) { toast(`Click the remote screen and press ${/Mac/.test(navigator.platform) ? '⌘V' : 'Ctrl+V'}. It pastes what you copied here.`, 'info'); screen.current?.focus(); return; }
      const t = prompt('Paste the text to send to ' + d.name); if (t) { send({ t: 'clip', text: t }); toast('Clipboard sent'); }
    }
  };
  const key = (code: string) => { send({ t: 'kd', code }); send({ t: 'ku', code }); };
  const combo = (...codes: string[]) => { codes.forEach((c) => send({ t: 'kd', code: c })); [...codes].reverse().forEach((c) => send({ t: 'ku', code: c })); };
  // Types a whole block of text on the remote. Line breaks become Shift+Enter, so chat boxes
  // don't send half a message; `enter` presses Enter once at the end. Returns false if offline.
  const typeText = (text: string, enter: boolean) => {
    if (ws.current?.readyState !== WebSocket.OPEN) return false;
    text.replace(/\r\n?/g, '\n').split('\n').forEach((line, i) => {
      if (i > 0) combo('ShiftLeft', 'Enter');
      const cs = Array.from(line); // by code point, so emoji aren't split
      for (let j = 0; j < cs.length; j += 500) send({ t: 'text', s: cs.slice(j, j + 500).join('') });
    });
    if (enter) key('Enter');
    return true;
  };

  const [w, h] = size;
  const fit = w && h && box[0] && box[1] ? Math.min(box[0] / w, box[1] / h) : 0;
  const pickScreen = (i: number) => { setMon(i); send({ t: 'mon', mon: i }); };
  const steps = [
    { l: 'Checking permission', done: phase !== 'ticket' },
    { l: direct ? 'Connecting directly' : 'Connecting via your Hub', done: phase === 'video' || phase === 'live' },
    { l: 'Starting video', done: phase === 'live' },
  ];
  return (
    <div class="stage" role="application" aria-label={`Remote control of ${d.name}`}>
      <div class="screen" ref={screen} tabIndex={0} style={{ cursor: touch ? 'default' : readOnly ? 'default' : 'none' }}>
        <canvas ref={canvas} style={{ width: fit ? Math.floor(w * fit) : undefined, height: fit ? Math.floor(h * fit) : undefined, visibility: phase === 'live' ? 'visible' : 'hidden', cursor: touch || readOnly ? 'default' : 'crosshair', transform: zoom.s > 1 ? `scale(${zoom.s})` : undefined, transformOrigin: `${cursor.x * 100}% ${cursor.y * 100}%` }} />
        {touch && mode === 'trackpad' && !android && phase === 'live' && <CursorDot c={cursor} canvas={canvas.current} />}
        {phase === 'live' && (showStats || health) && (
          <div class="hud" ref={hud}>
            {health && <HealthPanel d={d} />}
            {showStats && <div class="statsbox">{w}×{h} · {stats.fps.toFixed(0)} fps · {(stats.kbps / 1000).toFixed(1)} Mbps · {stats.rtt} ms · {direct ? 'Direct' : 'Via Hub'} · {codec === 'h264' ? `H.264${encoder ? ` (${encoder})` : ''}` : 'JPEG'}</div>}
          </div>
        )}
        {phase === 'live' && !touch && !readOnly && <div class="hint-exit">Exit control: Ctrl+Alt+Shift</div>}
        {phase === 'live' && xfer && <div class="xfer" role="status"><span class="trunc">Sending {xfer.label}</span><b class="num">{Math.round(xfer.pct)}%</b><button onClick={xfer.cancel}>Cancel</button></div>}
        {phase === 'live' && readOnly && <div class="hint-exit">View only</div>}
        {phase !== 'live' && (
          <div class="connect" aria-live="polite">
            <h1 class="t2">{d.name}</h1>
            {(phase === 'ticket' || phase === 'connecting' || phase === 'video') && <>
              <Spinner size={40} />
              <div class="steps">{steps.map((s) => <div class={s.done ? 'ok' : ''}>{s.done ? <Check size={14} /> : <Circle size={10} />} {s.l}</div>)}</div>
              <Button variant="ghost" onClick={leave} style={{ color: '#EEF0F4' }}>Cancel</Button>
            </>}
            {phase === 'consent' && <><Spinner size={40} /><p>Waiting for someone at {d.name} to accept…</p><p class="caption" style={{ color: '#A3AAB8' }}>If nobody answers in 30 seconds, the request is refused.</p><Button variant="ghost" style={{ color: '#EEF0F4' }} onClick={leave}>Cancel</Button></>}
            {phase === 'error' && <><p style={{ color: '#F87171', maxWidth: 420 }}>{err || 'Something went wrong.'}</p><div class="row"><Button onClick={leave}>Back to device</Button><Button variant="primary" onClick={() => setN(n + 1)}>Try again</Button></div></>}
            {phase === 'ended' && <><p class="t3">Session ended{started ? ` · ${duration((Date.now() - started) / 1000)}` : ''}</p><div class="row"><Button onClick={leave}>Back to device</Button><Button variant="primary" onClick={() => { setStarted(0); setN(n + 1); }}><RotateCcw size={18} />Reconnect</Button></div></>}
          </div>
        )}
        {phase === 'live' && !touch && (
          <>
          <div class={`tb-handle ${dock} ${bar ? 'hidden' : ''}`} role="button" tabIndex={0} aria-label="Show remote control toolbar" title="Show toolbar"
            onPointerEnter={peekBar} onClick={peekBar} onKeyDown={(e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); showBar(); tb.current?.querySelector<HTMLElement>('button')?.focus(); } }}>
            {dock === 'top' ? <ChevronDown size={14} /> : <ChevronUp size={14} />}
          </div>
          <div ref={tb} class={`toolbar ${dock} ${bar ? '' : 'hidden'}`} role="toolbar" aria-label="Remote control" onPointerEnter={showBar} onPointerLeave={() => hideBarSoon()}
            onFocusOut={(e) => { if (!tb.current?.contains(e.relatedTarget as Node)) hideBarSoon(); }}>
            {mons.length > 1 && <Menu label={`Screen: ${mons[mon]?.name || mon + 1}`} up={dock === 'bottom'} icon={<><Monitor size={20} /><span class="monnum">{mon < mons.length && mons[mon]?.name === 'All screens' ? 'All' : mon + 1}</span></>}>{mons.map((m, i) => <button role="menuitem" onClick={() => pickScreen(i)}>{i === mon && <Check size={16} />}{m.name || `Screen ${i + 1}`} · {m.w}×{m.h}</button>)}</Menu>}
            <Menu label="Quality" up={dock === 'bottom'} icon={<Gauge size={20} />}>{qualities.map(([k, l]) => <button role="menuitem" onClick={() => { setQuality(k); localStorage.setItem('rouse.quality', k); send({ t: 'quality', quality: k }); }}>{quality === k && <Check size={16} />}{l}</button>)}</Menu>
            {!readOnly && !android && d.platform === 'windows' && <Button variant="icon" aria-label="Send Ctrl+Alt+Del" title="Ctrl+Alt+Del" onClick={() => send({ t: 'cad' })}><Command size={20} /></Button>}
            {!readOnly && <Button variant="icon" aria-label="Dictate" title="Dictate or type text to send" onClick={() => setDictate(true)}><Mic size={20} /></Button>}
            {!readOnly && <Button variant="icon" aria-label="Send my clipboard" title={remoteClip ? 'Clipboard synced' : 'Send clipboard'} onClick={sendClip}><Clipboard size={20} /></Button>}
            {!readOnly && <Button variant="icon" aria-label={kbLocked ? 'System keys captured' : 'Capture system keys'} title="Keyboard lock" aria-pressed={kbLocked} onClick={lockKeys}><Lock size={20} /></Button>}
            <Button variant="icon" aria-label={health ? 'Hide device health' : 'Show device health'} title="Device health (CPU, memory, temperature)" aria-pressed={health} onClick={toggleHealth}><Activity size={20} /></Button>
            <Button variant="icon" aria-label="Show stream stats" title="Stream stats" aria-pressed={showStats} onClick={() => setShowStats(!showStats)}><ChartLine size={20} /></Button>
            <Button variant="icon" aria-label={full ? 'Exit full screen' : 'Full screen'} onClick={toggleFull}>{full ? <Minimize size={20} /> : <Maximize size={20} />}</Button>
            <Button variant="icon" aria-label={dock === 'top' ? 'Move toolbar to bottom' : 'Move toolbar to top'} title={dock === 'top' ? 'Move toolbar to bottom' : 'Move toolbar to top'}
              onClick={() => { const nd = dock === 'top' ? 'bottom' : 'top'; setDock(nd); localStorage.setItem('rouse.dock', nd); }}>
              {dock === 'top' ? <PanelBottom size={20} /> : <PanelTop size={20} />}
            </Button>
            <span class="sep" />
            <Button variant="danger" size="s" onClick={end}><X size={16} />End</Button>
          </div>
          </>
        )}
        {phase === 'live' && touch && !android && !readOnly && <ScrollStrip onScroll={(dy) => send({ t: 'wh', dx: 0, dy })} />}
        {phase === 'live' && touch && zoom.s > 1 && <Button size="s" style={{ position: 'absolute', top: 12, right: 12, zIndex: 5 }} onClick={() => setZoom({ s: 1, x: 0, y: 0 })}>Reset zoom</Button>}
      </div>
      {phase === 'live' && touch && (
        <div class="mbar" role="toolbar" aria-label="Remote control">
          {!readOnly && <Button variant="icon" aria-label="Keyboard" onClick={() => hidden.current?.focus()}><Keyboard size={20} /></Button>}
          {!readOnly && <Button variant="icon" aria-label="Dictate" onClick={() => setDictate(true)}><Mic size={20} /></Button>}
          {android ? <>
            <Button variant="icon" aria-label="Back" onClick={() => send({ t: 'global', a: 'back' })}><ArrowLeft size={20} /></Button>
            <Button variant="icon" aria-label="Home" onClick={() => send({ t: 'global', a: 'home' })}><Circle size={20} /></Button>
            <Button variant="icon" aria-label="Recent apps" onClick={() => send({ t: 'global', a: 'recents' })}><Square size={20} /></Button>
          </> : !readOnly && <div class="keybar">
            {[['Esc', 'Escape'], ['Tab', 'Tab'], ['⌫', 'Backspace'], ['↵', 'Enter'], ['←', 'ArrowLeft'], ['↑', 'ArrowUp'], ['↓', 'ArrowDown'], ['→', 'ArrowRight']].map(([l, c]) => <button onClick={() => key(c)}>{l}</button>)}
            <button onClick={() => combo('ControlLeft', 'KeyC')}>Ctrl C</button>
            <button onClick={() => combo('ControlLeft', 'KeyV')}>Ctrl V</button>
            <button onClick={() => combo(d.platform === 'darwin' ? 'MetaLeft' : 'MetaLeft')}>{d.platform === 'darwin' ? '⌘' : 'Win'}</button>
            {d.platform === 'windows' && <button onClick={() => send({ t: 'cad' })}>Ctrl Alt Del</button>}
            {Array.from({ length: 12 }, (_, i) => <button onClick={() => key('F' + (i + 1))}>F{i + 1}</button>)}
          </div>}
          {mons.length > 1 && <Menu up label={`Screen: ${mons[mon]?.name || mon + 1}`} icon={<><Monitor size={20} /><span class="monnum">{mons[mon]?.name === 'All screens' ? 'All' : mon + 1}</span></>}>
            {mons.map((m, i) => <button role="menuitem" onClick={() => pickScreen(i)}>{i === mon && <Check size={16} />}{m.name || `Screen ${i + 1}`} · {m.w}×{m.h}</button>)}
          </Menu>}
          {!android && <Button variant="icon" aria-label={mode === 'trackpad' ? 'Switch to touch mode' : 'Switch to trackpad mode'} onClick={() => setMode(mode === 'trackpad' ? 'touch' : 'trackpad')}>{mode === 'trackpad' ? <MousePointer2 size={20} /> : <Hand size={20} />}</Button>}
          <Menu up label="More" >
            {qualities.map(([k, l]) => <button role="menuitem" onClick={() => { setQuality(k); send({ t: 'quality', quality: k }); }}>{quality === k && <Check size={16} />}Quality: {l}</button>)}
            <hr />
            {!readOnly && <button role="menuitem" onClick={sendClip}><Clipboard size={16} />Send clipboard</button>}
            <button role="menuitem" onClick={toggleHealth}><Activity size={16} />{health ? 'Hide' : 'Show'} device health</button>
            <button role="menuitem" onClick={() => setShowStats(!showStats)}><ChartLine size={16} />{showStats ? 'Hide' : 'Show'} stream stats</button>
            <button role="menuitem" onClick={toggleFull}><Maximize size={16} />Full screen</button>
          </Menu>
          <span class="grow" />
          <Button variant="danger" size="s" onClick={end}>End</Button>
          <input ref={hidden} class="hidden-input" autoCapitalize="off" autoCorrect="off" autoComplete="off" spellcheck={false} aria-label="Type to the remote device"
            onInput={(e) => { const el = e.target as HTMLInputElement; if (el.value) send({ t: 'text', s: el.value }); el.value = ''; }}
            onKeyDown={(e) => { if (e.key === 'Backspace' || e.key === 'Enter') { e.preventDefault(); key(e.key === 'Enter' ? 'Enter' : 'Backspace'); } }} />
        </div>
      )}
      {phase === 'live' && touch && localStorage.getItem('rouse.rotateHint') !== '1' && innerHeight > innerWidth && (
        <div class="toast info" style={{ position: 'absolute', top: 12, left: 12, right: 12, zIndex: 6 }} onClick={() => localStorage.setItem('rouse.rotateHint', '1')}>
          Turn your phone sideways for a bigger view.<Button size="s" variant="ghost" onClick={() => localStorage.setItem('rouse.rotateHint', '1')}>OK</Button>
        </div>
      )}
      {dictate && phase === 'live' && !readOnly && <DictateSheet name={d.name} onSend={typeText} onClose={() => { setDictate(false); screen.current?.focus(); }} />}
    </div>
  );
}

// Dictate: speak (or type) into a big box with the phone keyboard's mic, check the words,
// then send them all at once. The draft is kept until it is sent, so nothing is lost if the
// page reloads or the connection drops.
const DRAFT = 'rouse.dictateDraft';
function DictateSheet({ name, onSend, onClose }: { name: string; onSend: (text: string, enter: boolean) => boolean; onClose: () => void }) {
  const [text, setText] = useState(() => localStorage.getItem(DRAFT) ?? '');
  const [enter, setEnter] = useState(localStorage.getItem('rouse.dictateEnter') === '1');
  const edit = (v: string) => { setText(v); localStorage.setItem(DRAFT, v); };
  const go = () => {
    if (!text.trim()) return;
    if (!onSend(text, enter)) { toast('Not connected. Your text is kept; try again after reconnecting.', 'error'); return; }
    toast(`Sent to ${name}`); localStorage.removeItem(DRAFT); onClose();
  };
  return (
    <Sheet title="Dictate" onClose={onClose}
      desc={<>Tap the 🎤 on your keyboard and speak. Check the words, then tap Send: they are typed where the cursor is on {name}.</>}
      footer={<>
        <Button variant="primary" onClick={go} disabled={!text.trim()}><Send size={18} />Send</Button>
        <Button onClick={() => edit('')} disabled={!text}>Clear</Button>
      </>}>
      <textarea class="input dictate" aria-label={`Text to type on ${name}`} value={text} onInput={(e) => edit((e.target as HTMLTextAreaElement).value)}
        placeholder="Speak or type here…" autoCapitalize="sentences" spellcheck
        onKeyDown={(e) => { if (e.key === 'Enter' && (e.ctrlKey || e.metaKey)) { e.preventDefault(); go(); } }} />
      <label class="row mt2 dictate-opt">
        <input type="checkbox" checked={enter} onChange={(e) => { const v = (e.target as HTMLInputElement).checked; setEnter(v); localStorage.setItem('rouse.dictateEnter', v ? '1' : '0'); }} />
        Press Enter after sending
      </label>
    </Sheet>
  );
}

// One-finger scroll strip on the right edge for phones: slide up or down to scroll the remote
// screen, like a phone's own scrolling (finger up = content moves up).
function ScrollStrip({ onScroll }: { onScroll: (dy: number) => void }) {
  const last = useRef<number | null>(null);
  const [active, setActive] = useState(false);
  const STEP = 14;
  return (
    <div
      class={`scroll-strip ${active ? 'on' : ''}`}
      role="scrollbar"
      aria-label="Scroll"
      aria-orientation="vertical"
      onPointerDown={(e) => { e.preventDefault(); e.stopPropagation(); (e.currentTarget as HTMLElement).setPointerCapture(e.pointerId); last.current = e.clientY; setActive(true); }}
      onPointerMove={(e) => {
        if (last.current === null) return;
        const notches = Math.trunc((e.clientY - last.current) / STEP);
        if (notches) { onScroll(-notches); last.current += notches * STEP; navigator.vibrate?.(4); }
      }}
      onPointerUp={() => { last.current = null; setActive(false); }}
      onPointerCancel={() => { last.current = null; setActive(false); }}
    >
      <span class="grip" />
    </div>
  );
}

function CursorDot({ c, canvas }: { c: { x: number; y: number }; canvas: HTMLCanvasElement | null }) {
  if (!canvas) return null;
  const r = canvas.getBoundingClientRect();
  const p = canvas.parentElement!.getBoundingClientRect();
  return (
    <svg class="vcursor" style={{ left: r.left - p.left + c.x * r.width, top: r.top - p.top + c.y * r.height }} viewBox="0 0 18 18" aria-hidden="true">
      <path d="M2 2l12 5-5 2-2 5z" fill="#fff" stroke="#000" stroke-width="1.2" stroke-linejoin="round" />
    </svg>
  );
}

/** Live health of the device being controlled. Fed by the live store (2 s samples while this tab is open). */
function HealthPanel({ d }: { d: Device }) {
  const m = d.metrics;
  const stale = !m || Date.now() - m.ts > 30_000;
  const tlevel = (c: number | null | undefined) => (c == null ? '' : c > 85 ? 'crit' : c >= 70 ? 'warn' : '');
  const bar = (v: number | null | undefined) => <span class="hbar"><span class={level(v)} style={{ width: `${Math.max(0, Math.min(100, v ?? 0))}%` }} /></span>;
  const mem = m && m.memTotal ? (m.memUsed / m.memTotal) * 100 : null;
  const disks = (m?.disks ?? []).filter((x) => x.total > 0).slice(0, 3);
  return (
    <div class="health" aria-label={`${d.name} health`}>
      <div class="hhead"><span class={`hdot ${d.status}`} />{d.name}<span class="hmuted">{d.status === 'online' ? (stale ? 'waiting for data' : 'live') : d.status}</span></div>
      {m && <>
        <div class="hrow"><span>CPU</span>{bar(m.cpu)}<b class={level(m.cpu)}>{pct(m.cpu)}</b></div>
        {m.gpu && m.gpu.pct != null && <div class="hrow"><span>GPU</span>{bar(m.gpu.pct)}<b class={level(m.gpu.pct)}>{pct(m.gpu.pct)}</b></div>}
        <div class="hrow"><span>RAM</span>{bar(mem)}<b class={level(mem)}>{bytes(m.memUsed)} / {bytes(m.memTotal, 0)}</b></div>
        {(m.tempCpu != null || m.tempGpu != null) && <div class="hrow"><span>Temp</span><b>{m.tempCpu != null && <span class={tlevel(m.tempCpu)}>CPU {temp(m.tempCpu)}</span>}{m.tempCpu != null && m.tempGpu != null && ' · '}{m.tempGpu != null && <span class={tlevel(m.tempGpu)}>GPU {temp(m.tempGpu)}</span>}</b></div>}
        {disks.map((x) => { const p = (x.used / x.total) * 100; return <div class="hrow"><span>{x.mount.length > 6 ? x.mount.slice(0, 6) + '…' : x.mount}</span>{bar(p)}<b class={level(p)}>{bytes(x.total - x.used, 0)} free</b></div>; })}
        <div class="hrow"><span>Net</span><b>↓ {rate(m.netRx)} · ↑ {rate(m.netTx)}</b></div>
        {m.battery && <div class="hrow"><span>Battery</span>{bar(m.battery.pct)}<b class={m.battery.pct <= 15 && !m.battery.charging ? 'crit' : ''}>{Math.round(m.battery.pct)}%{m.battery.charging ? ' ⚡' : ''}</b></div>}
        <div class="hrow"><span>Up</span><b>{duration(m.uptime)}{m.user ? ` · ${m.user}` : ''}{m.procs ? ` · ${m.procs} procs` : ''}</b></div>
      </>}
      {!m && <div class="hmuted">No readings yet.</div>}
    </div>
  );
}