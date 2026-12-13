// Terminal tab (03 §6.7): xterm.js over a WebSocket (direct or relayed).
import { useEffect, useRef, useState } from 'preact/hooks';
import { Terminal } from '@xterm/xterm';
import { FitAddon } from '@xterm/addon-fit';
import '@xterm/xterm/css/xterm.css';
import { Minus, Plus, Copy, ClipboardPaste, Eraser, Maximize, Minimize, RotateCcw } from 'lucide-preact';
import type { Device } from '../api/types';
import { openWS } from '../lib/session';
import { Button, Spinner, copyText } from '../ui/kit';
import { errorToast } from '../lib/toast';

function themeFromTokens() {
  const cs = getComputedStyle(document.documentElement);
  const v = (n: string) => cs.getPropertyValue(n).trim();
  const light = v('color-scheme') === 'light';
  return {
    background: v('--bg'), foreground: v('--text-1'), cursor: v('--brand'), cursorAccent: v('--bg'),
    selectionBackground: light ? '#F59E0B55' : '#FF8A4C55',
    black: light ? '#12151C' : '#1A1E27', red: v('--danger'), green: v('--online'), yellow: v('--waking'), blue: v('--asleep'),
    magenta: light ? '#C026D3' : '#E879F9', cyan: light ? '#0891B2' : '#22D3EE', white: light ? '#4B5363' : '#D7DBE3',
    brightBlack: v('--text-3'), brightRed: light ? '#B91C1C' : '#FCA5A5', brightGreen: light ? '#047857' : '#6EE7B7', brightYellow: light ? '#92400E' : '#FDE68A',
    brightBlue: light ? '#3730A3' : '#C7D2FE', brightMagenta: light ? '#A21CAF' : '#F5D0FE', brightCyan: light ? '#0E7490' : '#A5F3FC', brightWhite: light ? '#12151C' : '#FFFFFF',
  };
}

const keys: [string, string][] = [['Esc', '\x1b'], ['Tab', '\t'], ['↑', '\x1b[A'], ['↓', '\x1b[B'], ['←', '\x1b[D'], ['→', '\x1b[C'], ['|', '|'], ['~', '~'], ['/', '/'], ['-', '-']];

export function TerminalTab({ d }: { d: Device }) {
  const box = useRef<HTMLDivElement>(null);
  const term = useRef<Terminal | null>(null);
  const ws = useRef<WebSocket | null>(null);
  const fit = useRef<FitAddon | null>(null);
  const [state, setState] = useState<'connecting' | 'open' | 'ended' | 'error'>('connecting');
  const [msg, setMsg] = useState('');
  const [shell, setShell] = useState('');
  const [size, setSize] = useState(Number(localStorage.getItem('rouse.termFont')) || 14);
  const [full, setFull] = useState(false);
  const [ctrl, setCtrl] = useState(false);
  const [direct, setDirect] = useState(false);
  const [n, setN] = useState(0);
  const ctrlRef = useRef(false);
  ctrlRef.current = ctrl;

  useEffect(() => {
    const t = new Terminal({ fontFamily: getComputedStyle(document.documentElement).getPropertyValue('--mono'), fontSize: size, cursorBlink: true, theme: themeFromTokens(), scrollback: 5000, allowProposedApi: false });
    const f = new FitAddon();
    t.loadAddon(f);
    t.open(box.current!);
    f.fit();
    term.current = t; fit.current = f;
    const enc = new TextEncoder();
    let sock: WebSocket | null = null;
    let closed = false;
    setState('connecting');
    openWS(d.id, 'terminal', shell ? `&shell=${encodeURIComponent(shell)}` : '').then(({ ws: s, direct }) => {
      if (closed) { s.close(); return; }
      sock = s; ws.current = s; setDirect(direct);
      s.onopen = () => { s.send(JSON.stringify({ t: 'resize', cols: t.cols, rows: t.rows })); setState('open'); t.focus(); };
      s.onmessage = (ev) => {
        if (typeof ev.data !== 'string') { t.write(new Uint8Array(ev.data)); return; }
        try {
          const m = JSON.parse(ev.data);
          if (m.t === 'exit') { setMsg(`Session ended (exit code ${m.code})`); setState('ended'); }
          if (m.t === 'error') { setMsg(m.message); setState('error'); }
        } catch { /* ignore */ }
      };
      s.onclose = () => { setState((st) => (st === 'open' || st === 'connecting' ? 'ended' : st)); setMsg((m) => m || 'Session ended.'); };
    }).catch((e) => { if (e.code !== 'cancelled') { setMsg(e.message); setState('error'); } else { setMsg('Cancelled.'); setState('ended'); } });
    const dataSub = t.onData((s) => {
      if (ctrlRef.current && s.length === 1) {
        const c = s.toUpperCase().charCodeAt(0);
        if (c >= 64 && c <= 95) s = String.fromCharCode(c - 64);
        setCtrl(false);
      }
      if (sock?.readyState === WebSocket.OPEN) sock.send(enc.encode(s));
    });
    const resizeSub = t.onResize(({ cols, rows }) => { if (sock?.readyState === WebSocket.OPEN) sock.send(JSON.stringify({ t: 'resize', cols, rows })); });
    const ro = new ResizeObserver(() => { try { f.fit(); } catch { /* hidden */ } });
    ro.observe(box.current!);
    return () => { closed = true; ro.disconnect(); dataSub.dispose(); resizeSub.dispose(); sock?.close(); t.dispose(); };
  }, [d.id, shell, n]);

  useEffect(() => { if (term.current) { term.current.options.fontSize = size; fit.current?.fit(); localStorage.setItem('rouse.termFont', String(size)); } }, [size]);
  useEffect(() => { setTimeout(() => fit.current?.fit(), 50); }, [full]);
  useEffect(() => {
    if (!full) return;
    const k = (e: KeyboardEvent) => { if (e.key === 'Escape' && e.shiftKey) setFull(false); };
    window.addEventListener('keydown', k);
    return () => window.removeEventListener('keydown', k);
  }, [full]);

  const send = (s: string) => { const w = ws.current; if (w?.readyState === WebSocket.OPEN) w.send(new TextEncoder().encode(s)); term.current?.focus(); };
  const shells = d.capabilities?.shells ?? [];
  return (
    <div class="stack">
      <div class="row wrap gap2">
        {shells.length > 1 && (
          <select class="input" style={{ width: 'auto', minHeight: 36 }} value={shell} onChange={(e) => setShell((e.target as HTMLSelectElement).value)} aria-label="Shell">
            <option value="">Default shell</option>
            {shells.map((s) => <option value={s}>{s}</option>)}
          </select>
        )}
        <span class="caption">{state === 'open' ? (direct ? 'Connected directly' : 'Connected via Hub') : state === 'connecting' ? 'Connecting…' : ''}</span>
        <div class="row gap1" style={{ marginLeft: 'auto' }}>
          <Button variant="icon" size="s" aria-label="Smaller text" onClick={() => setSize(Math.max(10, size - 1))}><Minus size={18} /></Button>
          <Button variant="icon" size="s" aria-label="Bigger text" onClick={() => setSize(Math.min(24, size + 1))}><Plus size={18} /></Button>
          <Button variant="icon" size="s" aria-label="Copy selection" onClick={() => { const s = term.current?.getSelection(); if (s) copyText(s); }}><Copy size={18} /></Button>
          <Button variant="icon" size="s" aria-label="Paste" onClick={async () => { try { send(await navigator.clipboard.readText()); } catch (e) { errorToast('This browser blocked pasting. Use Ctrl+Shift+V in the terminal.'); } }}><ClipboardPaste size={18} /></Button>
          <Button variant="icon" size="s" aria-label="Clear" onClick={() => term.current?.clear()}><Eraser size={18} /></Button>
          <Button variant="icon" size="s" aria-label={full ? 'Exit full screen' : 'Full screen'} onClick={() => setFull(!full)}>{full ? <Minimize size={18} /> : <Maximize size={18} />}</Button>
        </div>
      </div>
      <div class={`term-wrap ${full ? 'full' : ''}`}>
        <div ref={box} style={{ width: '100%', height: '100%' }} />
        {state === 'connecting' && <div class="overlay"><div class="col" style={{ alignItems: 'center' }}><Spinner size={28} /><span class="muted">{d.askConsent || d.devicePrivacy?.askConsent ? `Waiting for someone at ${d.name} to accept…` : 'Starting the terminal…'}</span></div></div>}
        {(state === 'ended' || state === 'error') && (
          <div class="overlay"><div class="col" style={{ alignItems: 'center' }}><p class={state === 'error' ? 'danger-text' : ''}>{msg}</p><Button variant="primary" onClick={() => { setMsg(''); setN(n + 1); }}><RotateCcw size={18} />New session</Button></div></div>
        )}
        {full && <Button variant="secondary" size="s" style={{ position: 'absolute', right: 12, top: 12, zIndex: 3 }} onClick={() => setFull(false)}><Minimize size={16} />Exit</Button>}
      </div>
      <div class="keybar only-sm" role="toolbar" aria-label="Extra keys">
        <button aria-pressed={ctrl} onClick={() => setCtrl(!ctrl)}>Ctrl</button>
        <button onClick={() => send('\x1b')}>Alt</button>
        {keys.map(([l, s]) => <button onClick={() => send(s)}>{l}</button>)}
      </div>
    </div>
  );
}
