// Automations: saved scripts, run-on-many, results, and scheduled wake/shutdown.
import { useEffect, useState } from 'preact/hooks';
import { Plus, Play, Trash, Pencil, Clock, Zap, CircleCheck, CircleExclamationPoint, CircleDashed, Moon } from 'lucide-preact';
import { post, patch, del } from '../api/client';
import { on, deviceList, devices, me } from '../api/live';
import type { Script, ScriptRun, Schedule, Device } from '../api/types';
import { R, has } from '../api/types';
import { Button, Switch, Sheet, TextField, EmptyState, ErrorState, Skeleton, Field, Banner } from '../ui/kit';
import { href } from '../lib/router';
import { useLoad, useBusy, useTitle } from '../lib/hooks';
import { toast, errorToast } from '../lib/toast';
import { ago, abs } from '../lib/format';
import { askPIN } from '../lib/session';
import { ApiError } from '../api/client';

export function AutomationsPage({ tab }: { tab: string }) {
  useTitle('Automations');
  return (
    <div class="page" style={{ maxWidth: 960 }}>
      <div class="topbar"><h1 class="t1">Automations</h1></div>
      <nav class="tabs" aria-label="Automations sections">
        {[['scripts', 'Scripts'], ['runs', 'Results'], ['schedules', 'Schedules']].map(([k, l]) => <a href={href('/automations/' + k)} aria-current={tab === k ? 'page' : undefined}>{l}</a>)}
      </nav>
      {tab === 'scripts' && <Scripts />}
      {tab === 'runs' && <Runs />}
      {tab === 'schedules' && <Schedules />}
    </div>
  );
}

/** DevicePicker: checkboxes plus quick picks by tag. */
function DevicePicker({ value, onChange, right, filter }: { value: string[]; onChange: (v: string[]) => void; right: number; filter?: (d: Device) => boolean }) {
  const ds = deviceList.value.filter((d) => has(d.rights, right) && (!filter || filter(d)));
  const tags = [...new Set(ds.flatMap((d) => d.tags ?? []))];
  const set = new Set(value);
  return (
    <div class="field">
      <span class="label">Devices</span>
      <div class="row wrap gap2">
        <button type="button" class="chip" onClick={() => onChange(ds.map((d) => d.id))}>All</button>
        <button type="button" class="chip" onClick={() => onChange(ds.filter((d) => d.status === 'online').map((d) => d.id))}>Online now</button>
        {tags.map((t) => <button type="button" class="chip" onClick={() => onChange([...new Set([...value, ...ds.filter((d) => d.tags?.includes(t)).map((d) => d.id)])])}>#{t}</button>)}
        {value.length > 0 && <button type="button" class="chip" onClick={() => onChange([])}>Clear</button>}
      </div>
      <div class="rights mt2">
        {ds.map((d) => <label class="check"><input type="checkbox" checked={set.has(d.id)} onChange={(e) => onChange((e.target as HTMLInputElement).checked ? [...value, d.id] : value.filter((x) => x !== d.id))} /><span>{d.name}<span class="caption"> · {d.status}</span></span></label>)}
      </div>
      {ds.length === 0 && <span class="hint">No devices you can do this on.</span>}
    </div>
  );
}

const shells: [string, string][] = [['auto', 'Automatic (PowerShell on Windows, sh elsewhere)'], ['sh', 'sh'], ['bash', 'bash'], ['powershell', 'PowerShell'], ['cmd', 'cmd']];

function Scripts() {
  const scripts = useLoad<Script[]>('/api/scripts');
  const [edit, setEdit] = useState<Script | null>(null);
  const [runIt, setRunIt] = useState<Partial<Script> | null>(null);
  const canRun = deviceList.value.some((d) => has(d.rights, R.Scripts));
  const admin = me.value?.role === 'owner' || me.value?.role === 'admin';
  if (scripts.error) return <ErrorState error={scripts.error} onRetry={scripts.reload} />;
  return (
    <div class="stack">
      {!canRun && <Banner title="You can't run scripts">Ask the owner to give you the Scripts right on a device group.</Banner>}
      <div class="row wrap gap2">
        {canRun && <Button variant="primary" onClick={() => setRunIt({ name: 'Quick command', shell: 'auto', body: '' })}><Play size={18} />Run a command</Button>}
        {admin && <Button onClick={() => setEdit({ id: '', name: '', shell: 'auto', body: '', platforms: [], createdAt: 0, updatedAt: 0 })}><Plus size={18} />New script</Button>}
      </div>
      {!scripts.data ? <Skeleton h={160} /> : scripts.data.length === 0 ? (
        <EmptyState title="No saved scripts yet" text="Save commands you run often, like clearing temp files or checking for updates, then run them on many devices at once." />
      ) : (
        <div class="card flush list">{scripts.data.map((s) => (
          <div class="item">
            <Zap size={20} class="faint" />
            <div class="grow"><div class="strong">{s.name}</div><div class="caption mono trunc">{s.body.split('\n')[0]}</div></div>
            {canRun && <Button size="s" variant="primary" onClick={() => setRunIt(s)}><Play size={16} />Run</Button>}
            {admin && <Button variant="icon" size="s" aria-label={`Edit ${s.name}`} onClick={() => setEdit(s)}><Pencil size={18} /></Button>}
          </div>
        ))}</div>
      )}
      {edit && <ScriptSheet s={edit} close={() => setEdit(null)} saved={() => { setEdit(null); scripts.reload(); }} />}
      {runIt && <RunSheet s={runIt} close={() => setRunIt(null)} />}
    </div>
  );
}

function ScriptSheet({ s, close, saved }: { s: Script; close: () => void; saved: () => void }) {
  const [v, setV] = useState(s);
  const [busy, run] = useBusy();
  const save = () => run(async () => { try { s.id ? await patch(`/api/scripts/${s.id}`, v) : await post('/api/scripts', v); toast('Script saved'); saved(); } catch (e) { errorToast(e); } });
  const remove = () => run(async () => { try { await del(`/api/scripts/${s.id}`); toast('Script deleted'); saved(); } catch (e) { errorToast(e); } });
  return (
    <Sheet title={s.id ? 'Edit script' : 'New script'} wide onClose={close}
      footer={<>{s.id && <Button variant="danger" onClick={remove}><Trash size={18} />Delete</Button>}<Button onClick={close}>Cancel</Button><Button variant="primary" loading={busy} disabled={!v.name.trim() || !v.body.trim()} onClick={save}>Save</Button></>}>
      <div class="stack">
        <TextField label="Name" value={v.name} onInput={(name) => setV({ ...v, name })} placeholder="Free up disk space" />
        <Field label="Shell">{(id) => <select id={id} class="input" value={v.shell} onChange={(e) => setV({ ...v, shell: (e.target as HTMLSelectElement).value })}>{shells.map(([k, l]) => <option value={k}>{l}</option>)}</select>}</Field>
        <Field label="Commands" hint="Runs as the system service account on each device. Output is limited to 64 KB.">
          {(id, h) => <textarea id={id} aria-describedby={h} class="input mono" style={{ minHeight: 200, fontFamily: 'var(--mono)', fontSize: 14 }} value={v.body} spellcheck={false} onInput={(e) => setV({ ...v, body: (e.target as HTMLTextAreaElement).value })} />}
        </Field>
      </div>
    </Sheet>
  );
}

function RunSheet({ s, close }: { s: Partial<Script>; close: () => void }) {
  const [body, setBody] = useState(s.body ?? '');
  const [shell, setShell] = useState(s.shell ?? 'auto');
  const [targets, setTargets] = useState<string[]>([]);
  const [timeout, setTimeout_] = useState(60);
  const [busy, run] = useBusy();
  const go_ = () => run(async () => {
    let pin = '';
    for (let i = 0; i < 3; i++) {
      try {
        await post<ScriptRun>('/api/scripts/run', { scriptId: s.id ?? '', name: s.name, body: s.id ? '' : body, shell, devices: targets, timeout, pin });
        toast(`Running on ${targets.length} ${targets.length === 1 ? 'device' : 'devices'}`, 'ok', { label: 'View', run: () => { location.hash = '#/automations/runs'; } });
        close();
        return;
      } catch (e) {
        if (e instanceof ApiError && (e.code === 'pin_required' || e.code === 'bad_pin') && !e.hint) { const p = await askPIN(e.code === 'bad_pin' ? e.message : undefined); if (p == null) return; pin = p; continue; }
        errorToast(e); return;
      }
    }
  });
  return (
    <Sheet title={s.id ? `Run "${s.name}"` : 'Run a command'} wide onClose={close}
      footer={<><Button onClick={close}>Cancel</Button><Button variant="primary" loading={busy} disabled={!targets.length || (!s.id && !body.trim())} onClick={go_}><Play size={18} />Run on {targets.length || 'no'} {targets.length === 1 ? 'device' : 'devices'}</Button></>}>
      <div class="stack">
        {!s.id && <>
          <Field label="Shell">{(id) => <select id={id} class="input" value={shell} onChange={(e) => setShell((e.target as HTMLSelectElement).value)}>{shells.map(([k, l]) => <option value={k}>{l}</option>)}</select>}</Field>
          <Field label="Command">{(id) => <textarea id={id} class="input mono" style={{ minHeight: 120, fontFamily: 'var(--mono)', fontSize: 14 }} spellcheck={false} value={body} onInput={(e) => setBody((e.target as HTMLTextAreaElement).value)} placeholder="uptime" />}</Field>
        </>}
        {s.id && <pre class="pre-out">{s.body}</pre>}
        <DevicePicker value={targets} onChange={setTargets} right={R.Scripts} filter={(d) => !d.wakeOnly && d.capabilities?.terminal} />
        <TextField label="Stop after (seconds)" type="number" value={String(timeout)} onInput={(v) => setTimeout_(Math.max(5, Math.min(3600, Number(v) || 60)))} />
        {targets.some((id) => devices.value[id]?.status !== 'online') && <p class="caption">Offline devices are skipped. Wake them first if you need them.</p>}
      </div>
    </Sheet>
  );
}

function Runs() {
  const runs = useLoad<ScriptRun[]>('/api/scripts/runs');
  const [open, setOpen] = useState<string | null>(null);
  useEffect(() => on((t, r: ScriptRun) => { if (t === 'script_run') runs.set((xs) => [r, ...(xs ?? []).filter((x) => x.id !== r.id)]); }), []);
  if (runs.error) return <ErrorState error={runs.error} onRetry={runs.reload} />;
  if (!runs.data) return <Skeleton h={200} />;
  if (!runs.data.length) return <EmptyState title="No results yet" text="Run a script or command and each device's output shows up here, live." />;
  return (
    <div class="col">{runs.data.map((r) => {
      const res = Object.entries(r.results ?? {});
      const ok = res.filter(([, x]) => x.state === 'done' && x.code === 0).length;
      const running = res.filter(([, x]) => x.state === 'pending' || x.state === 'running').length;
      return (
        <div class="card">
          <button class="row" style={{ width: '100%', background: 'none', border: 0, color: 'inherit', cursor: 'pointer', textAlign: 'left', padding: 0 }} aria-expanded={open === r.id} onClick={() => setOpen(open === r.id ? null : r.id)}>
            <div class="grow"><div class="strong">{r.name}</div><div class="caption" title={abs(r.ts)}>{r.userName} · {ago(r.ts)}</div></div>
            <span class={`badge ${running ? '' : ok === res.length ? 'ok' : 'danger'}`}>{running ? `Running ${res.length - running}/${res.length}` : `${ok} of ${res.length} OK`}</span>
          </button>
          {open === r.id && <div class="col mt4">{res.map(([id, x]) => (
            <div>
              <div class="row gap2">
                {x.state === 'done' && x.code === 0 ? <CircleCheck size={16} style={{ color: 'var(--online)' }} /> : x.state === 'pending' || x.state === 'running' ? <CircleDashed size={16} class="faint" /> : x.state === 'offline' ? <Moon size={16} class="faint" /> : <CircleExclamationPoint size={16} style={{ color: 'var(--danger)' }} />}
                <span class="strong">{x.deviceName || devices.value[id]?.name || id}</span>
                <span class="caption">{x.state === 'done' ? `exit code ${x.code}` : x.state === 'offline' ? 'skipped, offline' : x.state}</span>
              </div>
              {(x.output || x.error) && <pre class="pre-out mt2">{x.error ? x.error + '\n' : ''}{x.output}</pre>}
            </div>
          ))}</div>}
        </div>
      );
    })}</div>
  );
}

const DAYS = ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'];
const actions: [string, string, number][] = [['wake', 'Wake', R.Wake], ['shutdown', 'Shut down', R.Power], ['sleep', 'Sleep', R.Power], ['restart', 'Restart', R.Power], ['lock', 'Lock', R.Power], ['script', 'Run a script', R.Scripts]];

function Schedules() {
  const sch = useLoad<Schedule[]>('/api/schedules');
  const scripts = useLoad<Script[]>('/api/scripts');
  const [edit, setEdit] = useState<Schedule | null>(null);
  const toggle = async (s: Schedule, enabled: boolean) => {
    sch.set((xs) => xs!.map((x) => (x.id === s.id ? { ...x, enabled } : x)));
    try { await patch(`/api/schedules/${s.id}`, { ...s, enabled }); } catch (e) { errorToast(e); sch.reload(); }
  };
  if (sch.error) return <ErrorState error={sch.error} onRetry={sch.reload} />;
  const days = (m: number) => m === 127 ? 'every day' : m === 62 ? 'weekdays' : m === 65 ? 'weekends' : DAYS.filter((_, i) => m & (1 << i)).join(', ');
  return (
    <div class="stack">
      <p class="muted">Times use the Hub's clock.</p>
      <div><Button variant="primary" onClick={() => setEdit({ id: '', name: '', action: 'wake', scriptId: '', devices: [], days: 62, at: '08:00', enabled: true, lastRun: 0, createdBy: '' })}><Plus size={18} />New schedule</Button></div>
      {!sch.data ? <Skeleton h={120} /> : sch.data.length === 0 ? <EmptyState title="Nothing scheduled" text="Wake your PC before you get home, or shut everything down at night." /> : (
        <div class="card flush list">{sch.data.map((s) => (
          <div class="item">
            <Clock size={20} class="faint" />
            <div class="grow">
              <div class="strong">{s.name}</div>
              <div class="caption">{actions.find((a) => a[0] === s.action)?.[1]} {(s.devices ?? []).map((id) => devices.value[id]?.name ?? '?').join(', ')} at {s.at}, {days(s.days)}{s.lastRun ? ` · last ran ${ago(s.lastRun)}` : ''}</div>
            </div>
            <Button variant="icon" size="s" aria-label={`Edit ${s.name}`} onClick={() => setEdit(s)}><Pencil size={18} /></Button>
            <Switch label={s.name} checked={s.enabled} onChange={(v) => toggle(s, v)} />
          </div>
        ))}</div>
      )}
      {edit && <ScheduleSheet s={edit} scripts={scripts.data ?? []} close={() => setEdit(null)} saved={() => { setEdit(null); sch.reload(); }} />}
    </div>
  );
}

function ScheduleSheet({ s, scripts, close, saved }: { s: Schedule; scripts: Script[]; close: () => void; saved: () => void }) {
  const [v, setV] = useState(s);
  const [busy, run] = useBusy();
  const right = actions.find((a) => a[0] === v.action)?.[2] ?? R.Power;
  const save = () => run(async () => { try { s.id ? await patch(`/api/schedules/${s.id}`, v) : await post('/api/schedules', v); toast('Schedule saved'); saved(); } catch (e) { errorToast(e); } });
  const remove = () => run(async () => { try { await del(`/api/schedules/${s.id}`); toast('Schedule deleted'); saved(); } catch (e) { errorToast(e); } });
  return (
    <Sheet title={s.id ? 'Edit schedule' : 'New schedule'} wide onClose={close}
      footer={<>{s.id && <Button variant="danger" onClick={remove}><Trash size={18} />Delete</Button>}<Button onClick={close}>Cancel</Button><Button variant="primary" loading={busy} disabled={!v.devices?.length || !v.days || (v.action === 'script' && !v.scriptId)} onClick={save}>Save</Button></>}>
      <div class="stack">
        <TextField label="Name" value={v.name} onInput={(name) => setV({ ...v, name })} placeholder="Wake gaming PC on weekdays" />
        <Field label="What should happen">{(id) => <select id={id} class="input" value={v.action} onChange={(e) => setV({ ...v, action: (e.target as HTMLSelectElement).value })}>{actions.map(([k, l]) => <option value={k}>{l}</option>)}</select>}</Field>
        {v.action === 'script' && <Field label="Script">{(id) => <select id={id} class="input" value={v.scriptId} onChange={(e) => setV({ ...v, scriptId: (e.target as HTMLSelectElement).value })}><option value="">Pick a script</option>{scripts.map((x) => <option value={x.id}>{x.name}</option>)}</select>}</Field>}
        <label class="field"><span class="label">Time</span><input class="input" type="time" value={v.at} onChange={(e) => setV({ ...v, at: (e.target as HTMLInputElement).value })} /></label>
        <div class="field"><span class="label">Days</span>
          <div class="row wrap gap2">{DAYS.map((d, i) => <button type="button" class="chip" aria-pressed={!!(v.days & (1 << i))} onClick={() => setV({ ...v, days: v.days ^ (1 << i) })}>{d}</button>)}</div>
        </div>
        <DevicePicker value={v.devices ?? []} onChange={(devices) => setV({ ...v, devices })} right={right} filter={(d) => v.action === 'wake' ? (d.macs?.length ?? 0) > 0 : !d.wakeOnly} />
      </div>
    </Sheet>
  );
}
