// Files tab (03 §6.8): browse, upload (resumable), download, rename, move, delete.
import { useEffect, useRef, useState } from 'preact/hooks';
import { signal } from '@preact/signals';
import { Folder, File as FileIcon, FileText, Image, Upload, Download, Pencil, Trash, FolderPlus, RefreshCw, Pause, Play, X, FolderInput, Eye, EyeOff } from 'lucide-preact';
import type { Device } from '../api/types';
import { filesConn, filesFetch, filesURL, dropFiles, type FilesConn } from '../lib/session';
import { Button, Sheet, TextField, Skeleton, EmptyState, ErrorState, Seg } from '../ui/kit';
import { bytes, ago, abs } from '../lib/format';
import { toast } from '../lib/toast';
import { useBusy } from '../lib/hooks';
import { ApiError } from '../api/client';

interface Entry { name: string; type: 'file' | 'dir' | 'link'; size: number; mtime: number; hidden: boolean; }

const imgExt = /\.(png|jpe?g|gif|webp|bmp|svg)$/i;
const txtExt = /\.(txt|log|md|json|ya?ml|toml|ini|conf|cfg|csv|xml|html?|css|js|ts|go|py|sh|ps1|bat|c|h|cpp|rs|java|kt)$/i;

// Upload tray is global so uploads survive tab switches.
interface Up { id: string; dev: string; name: string; dir: string; size: number; done: number; state: 'queued' | 'up' | 'paused' | 'error' | 'done'; err?: string; file: File; }
const uploads = signal<Up[]>([]);
const setUp = (id: string, p: Partial<Up>) => { uploads.value = uploads.value.map((u) => (u.id === id ? { ...u, ...p } : u)); };
const CHUNK = 4 << 20;

async function runUpload(u: Up, fc: FilesConn, onDone: () => void) {
  setUp(u.id, { state: 'up', err: undefined });
  const q = { path: u.dir, name: u.name, id: u.id };
  try {
    let off = (await filesFetch<{ offset: number }>(fc, '/upload', {}, q)).offset;
    while (off < u.size || (u.size === 0 && off === 0)) {
      if (uploads.value.find((x) => x.id === u.id)?.state !== 'up') return;
      const chunk = u.file.slice(off, Math.min(u.size, off + CHUNK));
      await filesFetch(fc, '/upload', { method: 'POST', body: chunk, headers: { 'Upload-Offset': String(off), 'Upload-Length': String(u.size), 'Content-Type': 'application/octet-stream' } }, q);
      off += chunk.size;
      setUp(u.id, { done: off });
      if (u.size === 0) break;
    }
    setUp(u.id, { state: 'done', done: u.size });
    onDone();
  } catch (e) { setUp(u.id, { state: 'error', err: (e as Error).message }); }
}

export function FilesTab({ d }: { d: Device }) {
  const [fc, setFc] = useState<FilesConn | null>(null);
  const [roots, setRoots] = useState<string[]>([]);
  const [sep, setSep] = useState('/');
  const [root, setRoot] = useState('');
  const [path, setPath] = useState('');
  const [entries, setEntries] = useState<Entry[] | null>(null);
  const [err, setErr] = useState<ApiError | null>(null);
  const [sel, setSel] = useState<Set<string>>(new Set());
  const [view, setView] = useState<'list' | 'grid'>((localStorage.getItem('rouse.filesView') as 'list') || (innerWidth >= 768 ? 'grid' : 'list'));
  const [hidden, setHidden] = useState(false);
  const [drag, setDrag] = useState(false);
  const [dialog, setDialog] = useState<null | { k: 'mkdir' | 'rename' | 'delete' | 'move' } | { k: 'preview'; e: Entry }>(null);
  const fileIn = useRef<HTMLInputElement>(null);
  const lastClick = useRef('');

  const connect = async (fresh = false) => {
    setErr(null);
    try {
      const c = await filesConn(d.id, fresh);
      setFc(c);
      const r = await filesFetch<{ roots: string[]; sep: string }>(c, '/roots');
      setRoots(r.roots ?? []); setSep(r.sep || '/');
      const first = r.roots?.[0] ?? '';
      setRoot(first); setPath(first);
    } catch (e) { setErr(e as ApiError); }
  };
  useEffect(() => { connect(); }, [d.id]);
  const list = async (p = path) => {
    if (!fc || !p) return;
    setEntries(null); setSel(new Set());
    try { setEntries((await filesFetch<{ entries: Entry[] }>(fc, '/list', {}, { path: p })).entries ?? []); setErr(null); }
    catch (e) {
      const ae = e as ApiError;
      if (ae.status === 401) { dropFiles(d.id); connect(true); return; }
      setErr(ae);
    }
  };
  useEffect(() => { list(); }, [fc, path]);
  useEffect(() => { localStorage.setItem('rouse.filesView', view); }, [view]);

  const join = (a: string, b: string) => (a.endsWith(sep) ? a + b : a + sep + b);
  const crumbs = (() => {
    if (!root) return [];
    const rel = path.slice(root.length).split(sep).filter(Boolean);
    const out = [{ label: rootLabel(root, d), p: root }];
    let cur = root;
    for (const s of rel) { cur = join(cur, s); out.push({ label: s, p: cur }); }
    return out;
  })();
  const shown = (entries ?? []).filter((e) => hidden || !e.hidden);
  const ro = fc?.readOnly;

  const open = (e: Entry) => {
    if (e.type === 'dir') { setPath(join(path, e.name)); return; }
    if ((imgExt.test(e.name) || txtExt.test(e.name)) && e.size < 1 << 20) setDialog({ k: 'preview', e });
    else download([e.name]);
  };
  const download = (names: string[]) => {
    if (!fc) return;
    for (const n of names) {
      const a = document.createElement('a');
      a.href = filesURL(fc, '/download', { path: join(path, n) }, true);
      a.download = n; a.rel = 'noopener';
      document.body.appendChild(a); a.click(); a.remove();
    }
  };
  const addUploads = (files: FileList | File[]) => {
    if (!fc || ro) return;
    const dir = path;
    for (const f of Array.from(files)) {
      const u: Up = { id: Math.random().toString(36).slice(2, 12), dev: d.id, name: f.name, dir, size: f.size, done: 0, state: 'queued', file: f };
      uploads.value = [...uploads.value, u];
      runUpload(u, fc, () => { if (path === dir) list(dir); });
    }
  };
  const toggle = (n: string) => { const s = new Set(sel); s.has(n) ? s.delete(n) : s.add(n); setSel(s); };
  const click = (e: Entry, ev: MouseEvent) => {
    if (sel.size > 0 || ev.ctrlKey || ev.metaKey) { toggle(e.name); return; }
    if (innerWidth < 768 || lastClick.current === e.name) { open(e); lastClick.current = ''; return; }
    lastClick.current = e.name;
    setTimeout(() => { if (lastClick.current === e.name) { lastClick.current = ''; open(e); } }, 250);
  };
  let pressT = 0;
  const press = (e: Entry) => ({
    onTouchStart: () => { pressT = window.setTimeout(() => { toggle(e.name); navigator.vibrate?.(10); pressT = -1; }, 450); },
    onTouchEnd: (ev: TouchEvent) => { if (pressT === -1) ev.preventDefault(); clearTimeout(pressT); },
    onTouchMove: () => clearTimeout(pressT),
  });

  if (err && !fc) return <ErrorState error={err} onRetry={() => connect(true)} />;
  return (
    <div class="stack" style={{ position: 'relative' }}
      onDragOver={(e) => { if (!ro && e.dataTransfer?.types.includes('Files')) { e.preventDefault(); setDrag(true); } }}
      onDragLeave={(e) => { if (e.currentTarget === e.target) setDrag(false); }}
      onDrop={(e) => { e.preventDefault(); setDrag(false); if (e.dataTransfer?.files.length) addUploads(e.dataTransfer.files); }}>
      <div class="row wrap gap2">
        {roots.length > 1 && (
          <select class="input" style={{ width: 'auto', minHeight: 36 }} value={root} onChange={(e) => { const r = (e.target as HTMLSelectElement).value; setRoot(r); setPath(r); }} aria-label="Location">
            {roots.map((r) => <option value={r}>{rootLabel(r, d)}</option>)}
          </select>
        )}
        <nav class="crumbs grow" aria-label="Folder path">{crumbs.map((c, i) => <><button onClick={() => setPath(c.p)} aria-current={i === crumbs.length - 1 ? 'location' : undefined}>{c.label}</button>{i < crumbs.length - 1 && <span class="faint">/</span>}</>)}</nav>
        <div class="row gap1">
          <Button variant="icon" size="s" aria-label={hidden ? 'Hide hidden files' : 'Show hidden files'} onClick={() => setHidden(!hidden)}>{hidden ? <EyeOff size={18} /> : <Eye size={18} />}</Button>
          <Button variant="icon" size="s" aria-label="Refresh" onClick={() => list()}><RefreshCw size={18} /></Button>
          <span class="hide-sm"><Seg label="View" value={view} onChange={setView} options={[['list', 'List'], ['grid', 'Grid']]} /></span>
          {!ro && <Button variant="icon" size="s" aria-label="New folder" onClick={() => setDialog({ k: 'mkdir' })}><FolderPlus size={18} /></Button>}
          {!ro && <Button size="s" variant="primary" onClick={() => fileIn.current?.click()}><Upload size={16} />Upload</Button>}
        </div>
        <input ref={fileIn} type="file" multiple hidden onChange={(e) => { const f = (e.target as HTMLInputElement).files; if (f) addUploads(f); (e.target as HTMLInputElement).value = ''; }} />
      </div>
      {ro && <p class="caption">You can view and download files on this device, but not change them.</p>}
      <div class="card flush" style={{ position: 'relative', minHeight: 200 }}>
        {drag && <div class="drop">Drop to upload to {crumbs[crumbs.length - 1]?.label}</div>}
        {err ? <ErrorState error={err} onRetry={() => list()} /> : !entries ? <div class="col" style={{ padding: 16 }}>{[1, 2, 3, 4, 5, 6].map(() => <Skeleton h={36} />)}</div> :
          shown.length === 0 ? <EmptyState art={false} title="This folder is empty." text={ro ? 'Nothing to see here.' : 'Drop files here, or upload them.'} action={!ro && <Button variant="primary" onClick={() => fileIn.current?.click()}><Upload size={18} />Upload files</Button>} /> :
          view === 'list' || innerWidth < 768 ? (
            <div role="listbox" aria-multiselectable="true" aria-label="Files">
              {shown.map((e) => (
                <div class="frow" role="option" aria-selected={sel.has(e.name)} onClick={(ev) => click(e, ev as MouseEvent)} onKeyDown={(ev) => { if (ev.key === 'Enter') open(e); if (ev.key === ' ') { ev.preventDefault(); toggle(e.name); } }} tabIndex={0} {...press(e)}>
                  {sel.size > 0 ? <input type="checkbox" checked={sel.has(e.name)} onClick={(ev) => { ev.stopPropagation(); toggle(e.name); }} aria-label={`Select ${e.name}`} /> : <EntryIcon e={e} />}
                  <div class="trunc"><span class={e.hidden ? 'muted' : ''}>{e.name}</span><div class="caption only-sm">{e.type === 'dir' ? 'Folder' : bytes(e.size)} · {ago(e.mtime)}</div></div>
                  <span class="caption num hide-sm" style={{ textAlign: 'right' }}>{e.type === 'dir' ? '' : bytes(e.size)}</span>
                  <span class="caption hide-sm" title={abs(e.mtime)}>{ago(e.mtime)}</span>
                </div>
              ))}
            </div>
          ) : (
            <div class="fgrid" role="listbox" aria-multiselectable="true" aria-label="Files">
              {shown.map((e) => (
                <div class="fcell" role="option" tabIndex={0} aria-selected={sel.has(e.name)} onClick={(ev) => click(e, ev as MouseEvent)} onKeyDown={(ev) => { if (ev.key === 'Enter') open(e); if (ev.key === ' ') { ev.preventDefault(); toggle(e.name); } }} title={e.name}>
                  <EntryIcon e={e} big />
                  <span class="trunc" style={{ maxWidth: '100%' }}>{e.name}</span>
                </div>
              ))}
            </div>
          )}
      </div>
      {sel.size > 0 && (
        <div class="actionbar" role="toolbar" aria-label="Selected files">
          <span class="strong grow">{sel.size} selected</span>
          <Button size="s" variant="ghost" onClick={() => download([...sel])}><Download size={16} /><span class="hide-sm">Download</span></Button>
          {!ro && sel.size === 1 && <Button size="s" variant="ghost" onClick={() => setDialog({ k: 'rename' })}><Pencil size={16} /><span class="hide-sm">Rename</span></Button>}
          {!ro && <Button size="s" variant="ghost" onClick={() => setDialog({ k: 'move' })}><FolderInput size={16} /><span class="hide-sm">Move</span></Button>}
          {!ro && <Button size="s" variant="danger" onClick={() => setDialog({ k: 'delete' })}><Trash size={16} /><span class="hide-sm">Delete</span></Button>}
          <Button variant="icon" size="s" aria-label="Clear selection" onClick={() => setSel(new Set())}><X size={18} /></Button>
        </div>
      )}
      {fc && dialog && <FileDialog d={d} fc={fc} dialog={dialog} path={path} sel={[...sel]} join={join} close={() => setDialog(null)} done={() => { setDialog(null); list(); }} download={download} />}
      <UploadTray dev={d.id} fc={fc} onDone={() => list()} />
    </div>
  );
}

function rootLabel(r: string, d: Device) {
  if (/^[A-Z]:\\?$/i.test(r)) return r.slice(0, 2);
  if (d.platform === 'android' && /emulated|sdcard/.test(r)) return 'Phone storage';
  const parts = r.split(/[\\/]/).filter(Boolean);
  return parts.length ? (parts.length > 1 && parts[0] === 'home' ? 'Home' : parts[parts.length - 1]) : r;
}

function EntryIcon({ e, big }: { e: Entry; big?: boolean }) {
  const s = big ? 40 : 20;
  const I = e.type === 'dir' ? Folder : imgExt.test(e.name) ? Image : txtExt.test(e.name) ? FileText : FileIcon;
  return <I size={s} strokeWidth={1.5} style={{ color: e.type === 'dir' ? 'var(--brand)' : 'var(--text-2)' }} aria-hidden="true" />;
}

function FileDialog({ d, fc, dialog, path, sel, join, close, done, download }: {
  d: Device; fc: FilesConn; dialog: { k: string; e?: Entry }; path: string; sel: string[]; join: (a: string, b: string) => string; close: () => void; done: () => void; download: (n: string[]) => void;
}) {
  const [v, setV] = useState(dialog.k === 'rename' ? sel[0] : dialog.k === 'move' ? path : '');
  const [err, setErr] = useState<string | null>(null);
  const [busy, run] = useBusy();
  const op = (body: Record<string, unknown>, msg: string) => run(async () => {
    try { await filesFetch(fc, '/op', { method: 'POST', body: JSON.stringify(body), headers: { 'Content-Type': 'application/json' } }); toast(msg); done(); }
    catch (e) { setErr((e as Error).message); }
  });
  const trashWord = d.platform === 'windows' ? 'Recycle Bin' : d.platform === 'darwin' ? 'Trash' : 'trash';
  switch (dialog.k) {
    case 'mkdir':
      return <Sheet title="New folder" onClose={close} footer={<><Button onClick={close}>Cancel</Button><Button variant="primary" loading={busy} disabled={!v.trim()} onClick={() => op({ op: 'mkdir', path, name: v.trim() }, 'Folder created')}>Create</Button></>}>
        <form onSubmit={(e) => { e.preventDefault(); v.trim() && op({ op: 'mkdir', path, name: v.trim() }, 'Folder created'); }}><TextField label="Name" value={v} onInput={setV} error={err} /></form></Sheet>;
    case 'rename':
      return <Sheet title={`Rename ${sel[0]}`} onClose={close} footer={<><Button onClick={close}>Cancel</Button><Button variant="primary" loading={busy} disabled={!v.trim() || v === sel[0]} onClick={() => op({ op: 'rename', path: join(path, sel[0]), name: v.trim() }, 'Renamed')}>Rename</Button></>}>
        <form onSubmit={(e) => { e.preventDefault(); op({ op: 'rename', path: join(path, sel[0]), name: v.trim() }, 'Renamed'); }}><TextField label="New name" value={v} onInput={setV} error={err} /></form></Sheet>;
    case 'move':
      return <Sheet title={`Move ${sel.length === 1 ? sel[0] : `${sel.length} items`}`} desc="Type the folder to move into." onClose={close} footer={<><Button onClick={close}>Cancel</Button><Button variant="primary" loading={busy} disabled={!v.trim() || v === path} onClick={() => op({ op: 'move', paths: sel.map((n) => join(path, n)), to: v.trim() }, 'Moved')}>Move</Button></>}>
        <TextField label="Destination folder" mono value={v} onInput={setV} error={err} /></Sheet>;
    case 'delete':
      return <Sheet title={`Move ${sel.length === 1 ? sel[0] : `${sel.length} items`} to the ${trashWord} on ${d.name}?`} desc={`You can restore ${sel.length === 1 ? 'it' : 'them'} from the ${trashWord} on ${d.name}.`} onClose={close}
        footer={<><Button onClick={close}>Cancel</Button><Button variant="danger" loading={busy} onClick={() => op({ op: 'delete', paths: sel.map((n) => join(path, n)) }, `Moved to the ${trashWord}`)}>Move to {trashWord}</Button></>}>
        {err && <p class="danger-text">{err}</p>}</Sheet>;
    case 'preview':
      return <Preview fc={fc} e={dialog.e!} p={join(path, dialog.e!.name)} close={close} download={() => download([dialog.e!.name])} />;
  }
  return null;
}

function Preview({ fc, e, p, close, download }: { fc: FilesConn; e: Entry; p: string; close: () => void; download: () => void }) {
  const [text, setText] = useState<string | null>(null);
  const url = filesURL(fc, '/download', { path: p }, true);
  const img = imgExt.test(e.name);
  useEffect(() => { if (!img) fetch(url).then((r) => r.text()).then(setText).catch(() => setText("Couldn't load this file.")); }, [p]);
  return (
    <Sheet wide title={e.name} desc={`${bytes(e.size)} · ${abs(e.mtime)}`} onClose={close} footer={<><Button onClick={close}>Close</Button><Button variant="primary" onClick={download}><Download size={18} />Download</Button></>}>
      {img ? <img src={url} alt={e.name} style={{ maxWidth: '100%', maxHeight: '60dvh', display: 'block', margin: '0 auto', borderRadius: 8 }} />
        : text == null ? <Skeleton h={200} /> : <pre class="pre-out" style={{ maxHeight: '60dvh' }}>{text}</pre>}
    </Sheet>
  );
}

function UploadTray({ dev, fc, onDone }: { dev: string; fc: FilesConn | null; onDone: () => void }) {
  const mine = uploads.value.filter((u) => u.dev === dev);
  if (!mine.length) return null;
  const active = mine.filter((u) => u.state !== 'done').length;
  return (
    <div class="tray card" role="region" aria-label="Uploads">
      <div class="row between"><span class="strong">{active ? `Uploading ${active} ${active === 1 ? 'file' : 'files'}` : 'Uploads finished'}</span>
        {!active && <Button variant="icon" size="s" aria-label="Close uploads" onClick={() => { uploads.value = uploads.value.filter((u) => u.dev !== dev); }}><X size={16} /></Button>}</div>
      <div class="col gap2 mt2" style={{ maxHeight: 240, overflowY: 'auto' }}>
        {mine.map((u) => (
          <div>
            <div class="row gap2"><span class="trunc grow caption">{u.name}</span>
              <span class="caption num">{u.state === 'done' ? 'Done' : u.state === 'error' ? 'Failed' : `${Math.round((u.done / Math.max(1, u.size)) * 100)}%`}</span>
              {u.state === 'up' && <Button variant="icon" size="s" aria-label={`Pause ${u.name}`} onClick={() => setUp(u.id, { state: 'paused' })}><Pause size={14} /></Button>}
              {(u.state === 'paused' || u.state === 'error') && fc && <Button variant="icon" size="s" aria-label={`Resume ${u.name}`} onClick={() => runUpload(u, fc, onDone)}><Play size={14} /></Button>}
            </div>
            <div class="mini"><div class="bar"><i style={{ width: `${(u.done / Math.max(1, u.size)) * 100}%`, background: u.state === 'error' ? 'var(--danger)' : undefined }} /></div></div>
            {u.err && <div class="caption danger-text">{u.err}</div>}
          </div>
        ))}
      </div>
    </div>
  );
}
