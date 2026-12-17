// Device page (03 §6.5, §6.9) with tabs. Control, Terminal and Files load lazily.
import { useEffect, useMemo, useState } from 'preact/hooks';
import { lazy, Suspense } from 'preact/compat';
import { ArrowLeft, Lock, Moon, RotateCw, PowerOff, Power, LayoutDashboard, MousePointer2, SquareTerminal, FolderOpen, MessageSquare, Settings as Cog, Send } from 'lucide-preact';
import { devices, watch, on } from '../api/live';
import { post } from '../api/client';
import type { Device, Point, PowerEvent, Activity, Message } from '../api/types';
import { R, has } from '../api/types';
import { Button, StatusPill, DeviceIcon, RingGauge, Sheet, Spinner, Banner, Seg, Skeleton, EmptyState } from '../ui/kit';
import { Chart } from '../ui/chart';
import { WakeAction } from '../ui/wake';
import { WhySheet } from './why';
import { go, href } from '../lib/router';
import { bytes, pct, temp, tempWord, loadWord, duration, ago, rate, abs, clock, level, groupByDay } from '../lib/format';
import { useLoad, useNow, useTitle, useBusy } from '../lib/hooks';
import { power, wake } from '../lib/actions';
import { errorToast } from '../lib/toast';
import { DeviceSettings } from './device-settings';
import { describe } from './activity-text';

const Control = lazy(() => import('../desktop/viewer').then((m) => m.Viewer));
const Terminal = lazy(() => import('./terminal').then((m) => m.TerminalTab));
const Files = lazy(() => import('./files').then((m) => m.FilesTab));

export function DevicePage({ id, tab }: { id: string; tab: string }) {
  const d = devices.value[id];
  useTitle(d?.name ?? 'Device');
  useEffect(() => { watch(d && d.status === 'online' && (tab === 'overview' || tab === 'control') ? [id] : []); return () => watch([]); }, [id, tab, d?.status]);
  if (!d) {
    return <div class="page"><EmptyState title="That device isn't here" text="It may have been removed, or you no longer have access to it." action={<Button variant="primary" onClick={() => go('/')}>Back to devices</Button>} /></div>;
  }
  if (tab === 'control') {
    return <Suspense fallback={<div class="stage"><div class="connect"><Spinner size={32} /></div></div>}><Control d={d} /></Suspense>;
  }
  const tabs = [
    { k: 'overview', l: 'Overview', i: LayoutDashboard, show: true },
    { k: 'control', l: 'Control', i: MousePointer2, show: has(d.rights, R.Control) && !d.wakeOnly },
    { k: 'terminal', l: 'Terminal', i: SquareTerminal, show: has(d.rights, R.Terminal) && d.capabilities?.terminal },
    { k: 'files', l: 'Files', i: FolderOpen, show: has(d.rights, R.Files) && d.capabilities?.files },
    { k: 'power', l: 'Power', i: Power, show: has(d.rights, R.Power) || has(d.rights, R.Wake) },
    { k: 'chat', l: 'Chat', i: MessageSquare, show: has(d.rights, R.Message) && !d.wakeOnly },
    { k: 'settings', l: 'Settings', i: Cog, show: true },
  ].filter((t) => t.show);
  const addr = d.addresses?.magicdns || d.addresses?.tailscale?.[0] || d.wakeIp || d.addresses?.lan?.[0] || '';
  return (
    <div class="page">
      <div class="topbar">
        <Button variant="icon" aria-label="Back to devices" onClick={() => go('/')}><ArrowLeft size={22} /></Button>
        <DeviceIcon d={d} lg />
        <div class="grow">
          <div class="row gap2 wrap"><h1 class="t1 trunc">{d.name}</h1><StatusPill d={d} /></div>
          <div class="caption trunc">{[d.isHub && 'Hub', addr, d.os].filter(Boolean).join(' · ')}</div>
        </div>
        <div class="hide-sm"><WakeAction d={d} compact /></div>
      </div>
      <div class="only-sm" style={{ marginBottom: 16 }}><WakeAction d={d} /></div>
      {d.blocked && <Banner kind="danger" title="This device is disconnected">Nobody can control it, and it can't reach the Hub. Reconnect it in Settings when it's safe.</Banner>}
      {!d.blocked && d.status === 'online' && (!d.allowControl || !d.devicePrivacy?.allowControl) && (
        <Banner kind="info" title="Remote control is off">{!d.devicePrivacy?.allowControl ? 'Someone at the device turned it off from the Rouse icon.' : 'Turn it on in Settings to use Control, Terminal and Files.'}</Banner>
      )}
      <nav class="tabs" aria-label="Device sections">
        {tabs.map((t) => <a href={href(`/d/${id}/${t.k}`)} aria-current={tab === t.k ? 'page' : undefined}><t.i size={16} />{t.l}</a>)}
      </nav>
      <Suspense fallback={<Skeleton h={320} r={16} />}>
        {tab === 'overview' && <Overview d={d} />}
        {tab === 'terminal' && <Terminal d={d} />}
        {tab === 'files' && <Files d={d} />}
        {tab === 'power' && <PowerTab d={d} />}
        {tab === 'chat' && <Chat d={d} />}
        {tab === 'settings' && <DeviceSettings d={d} />}
      </Suspense>
      <WhySheet />
    </div>
  );
}

function Overview({ d }: { d: Device }) {
  const m = d.metrics;
  const online = d.status === 'online';
  const [range, setRange] = useState<'1h' | '24h' | '7d'>('1h');
  const hist = useLoad<Point[]>(`/api/devices/${d.id}/metrics?range=${range}`, [range]);
  const acts = useLoad<Activity[]>(`/api/activity?device=${d.id}`);
  const tl = useLoad<{ timeline: PowerEvent[] }>(`/api/devices/${d.id}`);
  // Append live samples to the 1h chart.
  const [live, setLive] = useState<Point[]>([]);
  useEffect(() => { setLive([]); }, [range, d.id]);
  useEffect(() => {
    if (range !== '1h' || !m) return;
    setLive((xs) => xs.length && xs[xs.length - 1].ts >= m.ts ? xs : [...xs.slice(-600), {
      ts: m.ts, cpu: m.cpu, mem: m.memTotal ? (m.memUsed / m.memTotal) * 100 : null, tempCpu: m.tempCpu, tempGpu: m.tempGpu,
      gpu: m.gpu?.pct ?? null, netRx: m.netRx, netTx: m.netTx, disk: null, battery: m.battery?.pct ?? null,
    }]);
  }, [m?.ts]);
  const pts = useMemo(() => [...(hist.data ?? []), ...live.filter((p) => !hist.data?.length || p.ts > hist.data[hist.data.length - 1].ts)], [hist.data, live]);
  const ts = pts.map((p) => p.ts);
  const s = (k: keyof Point) => pts.map((p) => p[k] as number | null);
  const memPct = m?.memTotal ? (m.memUsed / m.memTotal) * 100 : null;
  const hasTemp = pts.some((p) => p.tempCpu != null || p.tempGpu != null);
  return (
    <div class="stack-lg">
      {online && m ? (
        <div class="card meters">
          <RingGauge label="CPU" value={m.cpu} word={loadWord(m.cpu)} />
          <RingGauge label="Memory" value={memPct} word={m.memTotal ? `${bytes(m.memUsed)} of ${bytes(m.memTotal)}` : ''} />
          {m.battery ? <RingGauge label="Battery" value={m.battery.pct} text={`${Math.round(m.battery.pct)}%`} word={m.battery.charging ? 'charging' : 'on battery'} />
            : <RingGauge label="GPU" value={m.gpu?.pct ?? null} word={m.gpu?.name ?? (d.capabilities.gpu ? '' : 'not detected')} />}
          <RingGauge label="Temperature" value={(m.tempGpu ?? m.tempCpu) == null ? null : Math.min(100, (m.tempGpu ?? m.tempCpu)!)} text={temp(m.tempGpu ?? m.tempCpu)} word={tempWord(m.tempGpu ?? m.tempCpu) || 'no sensor'} />
        </div>
      ) : !d.wakeOnly && (
        <div class="card"><p class="muted">{d.status === 'waking' ? 'Waiting for it to start…' : `Offline since ${ago(d.lastSeen)}. Live numbers appear when it's awake.`}</p></div>
      )}
      {!d.wakeOnly && <section>
        <div class="section-title"><h2 class="t3">History</h2><Seg label="Time range" value={range} onChange={setRange} options={[['1h', '1h'], ['24h', '24h'], ['7d', '7d']]} /></div>
        <div class="grid g2">
          <div class="card"><div class="micro">CPU {d.capabilities.gpu && '& GPU'}</div>
            <Chart loading={hist.loading && !pts.length} ts={ts} max={100} fmt={pct} series={[{ label: 'CPU', color: 'var(--brand)', values: s('cpu') }, ...(d.capabilities.gpu ? [{ label: 'GPU', color: 'var(--asleep)', values: s('gpu') }] : [])]} /></div>
          <div class="card"><div class="micro">Memory</div><Chart loading={hist.loading && !pts.length} ts={ts} max={100} fmt={pct} series={[{ label: 'Memory', color: 'var(--brand)', values: s('mem') }]} /></div>
          <div class="card"><div class="micro">Network</div><Chart loading={hist.loading && !pts.length} ts={ts} fmt={rate} series={[{ label: 'Down', color: 'var(--online)', values: s('netRx') }, { label: 'Up', color: 'var(--waking)', values: s('netTx') }]} /></div>
          <div class="card"><div class="micro">Temperature</div><Chart loading={hist.loading && !pts.length} ts={hasTemp ? ts : []} fmt={temp} empty="This device doesn't report temperatures." series={[{ label: 'CPU', color: 'var(--brand)', values: s('tempCpu') }, { label: 'GPU', color: 'var(--asleep)', values: s('tempGpu') }]} /></div>
        </div>
      </section>}
      {online && (m?.disks?.length ?? 0) > 0 && (
        <section class="card">
          <h2 class="t3">Disks</h2>
          <div class="col gap4">{m!.disks!.map((x) => { const p = x.total ? (x.used / x.total) * 100 : 0; return (
            <div class={`disk ${level(p)}`}><div class="row between"><span class="strong trunc">{x.mount}</span><span class="caption num">{bytes(x.used)} of {bytes(x.total)} used</span></div><div class="bar"><i style={{ width: p + '%' }} /></div></div>
          ); })}</div>
        </section>
      )}
      <div class="grid g2">
        <section class="card"><h2 class="t3">System</h2><SystemTable d={d} /></section>
        <section class="card">
          <h2 class="t3">Power, last 7 days</h2>
          {tl.loading ? <Skeleton h={20} /> : <PowerStrip events={tl.data?.timeline ?? []} />}
          <div class="row between caption mt2"><span>7 days ago</span><span>Now</span></div>
          <div class="legend mt2"><span><i style={{ background: 'var(--online)' }} />On</span><span><i style={{ background: 'var(--asleep)' }} />Asleep</span><span><i style={{ background: 'var(--surface-3)' }} />Off</span></div>
        </section>
      </div>
      <section class="card">
        <div class="row between"><h2 class="t3">Recent activity</h2><a href={href('/activity?device=' + d.id)}>See all</a></div>
        {acts.loading ? <Skeleton h={120} /> : (acts.data ?? []).length === 0 ? <p class="muted mt2">Nothing yet.</p> :
          <div class="mt2">{acts.data!.slice(0, 5).map((a) => <div class="tl-row"><div class="grow"><div>{describe(a)}</div><div class="caption" title={abs(a.ts)}>{ago(a.ts)}</div></div></div>)}</div>}
      </section>
    </div>
  );
}

function SystemTable({ d }: { d: Device }) {
  const det = d.details ?? ({} as Device['details']);
  const m = d.metrics;
  const rows: [string, string | undefined][] = [
    ['Operating system', det.os || d.os],
    ['Kernel', det.kernel],
    ['Model', det.model],
    ['Processor', det.cpuModel && `${det.cpuModel}${det.cores ? ` · ${det.cores} cores` : ''}`],
    ['Memory', det.memTotal ? bytes(det.memTotal) : undefined],
    ['Graphics', det.gpuName],
    ['Signed-in user', m?.user || det.user],
    ['Uptime', d.status === 'online' && m?.uptime ? duration(m.uptime) : undefined],
    ['Last boot', det.bootTime ? abs(det.bootTime * 1000) : undefined],
    ['Rouse version', d.version],
    ['Tailscale', [d.addresses?.magicdns, ...(d.addresses?.tailscale ?? [])].filter(Boolean).join(', ') || undefined],
    ['Local network', (d.addresses?.lan ?? []).join(', ') || d.wakeIp || undefined],
    ['Network card (MAC)', (d.macs ?? []).join(', ') || undefined],
    ['Can wake others', d.capabilities?.wake ? `Yes, on ${(d.addresses?.subnets ?? []).join(', ') || 'its local network'}${d.addresses?.wired ? ' (wired)' : ''}` : d.wakeOnly ? undefined : 'No'],
    ['Screens', det.displays?.length ? det.displays.map((x) => `${x.w}×${x.h}`).join(', ') : undefined],
    ['Added', abs(d.createdAt)],
  ];
  return (
    <>
      <table class="kv"><tbody>{rows.filter(([, v]) => v).map(([k, v]) => <tr><td>{k}</td><td style={{ wordBreak: 'break-word' }}>{v}</td></tr>)}</tbody></table>
      {(det.networks?.length || det.extra) && <details class="mt2"><summary>Details</summary>
        <table class="kv"><tbody>
          {(det.networks ?? []).map((n) => <tr><td>{n.name}</td><td class="mono">{[n.mac, ...n.addrs].filter(Boolean).join(' · ')}</td></tr>)}
          {Object.entries(det.extra ?? {}).map(([k, v]) => <tr><td>{k}</td><td>{v}</td></tr>)}
        </tbody></table></details>}
    </>
  );
}

function PowerStrip({ events }: { events: PowerEvent[] }) {
  const end = Date.now(), start = end - 7 * 864e5;
  const segs: { from: number; to: number; state: string }[] = [];
  let cur = { at: start, state: 'off' };
  const evs = [...events].sort((a, b) => a.ts - b.ts);
  for (const e of evs) {
    if (e.ts <= start) { cur = { at: start, state: e.state }; continue; }
    segs.push({ from: cur.at, to: e.ts, state: cur.state });
    cur = { at: e.ts, state: e.state };
  }
  segs.push({ from: cur.at, to: end, state: cur.state });
  const cls = (s: string) => (s === 'online' || s === 'on' ? 'on' : s === 'asleep' || s === 'sleep' ? 'sleep' : 'off');
  return (
    <div class="ptl" role="img" aria-label="Power timeline for the last 7 days">
      {segs.filter((s) => s.to > s.from).map((s) => <i class={cls(s.state)} style={{ width: ((s.to - s.from) / (end - start)) * 100 + '%' }} title={`${cls(s.state) === 'on' ? 'On' : cls(s.state) === 'sleep' ? 'Asleep' : 'Off'} · ${abs(s.from)}`} />)}
    </div>
  );
}

const powerRows = [
  { op: 'lock', title: 'Lock', desc: 'Locks the screen. Nothing closes.', icon: Lock },
  { op: 'sleep', title: 'Sleep', desc: 'Saves power. Wake it again from here.', icon: Moon },
  { op: 'restart', title: 'Restart', desc: 'Closes all apps and starts again.', icon: RotateCw, confirm: true },
  { op: 'shutdown', title: 'Shut down', desc: 'Turns it off. Wake it from here if Wake-on-LAN is set up.', icon: PowerOff, confirm: true, danger: true },
];

function PowerTab({ d }: { d: Device }) {
  const [ask, setAsk] = useState<string | null>(null);
  const [always, setAlways] = useState(localStorage.getItem('rouse.askPower') !== 'no');
  const [busy, run] = useBusy();
  const supported = new Set(d.capabilities?.power ?? []);
  const online = d.status === 'online';
  const reason = (op: string) => {
    if (!has(d.rights, R.Power)) return "You don't have permission for power actions on this device.";
    if (d.wakeOnly) return 'Rouse isn\'t installed on this device, so it can only be woken.';
    if (!online) return 'It\'s offline right now.';
    if (!supported.has(op)) return d.platform === 'android' ? "Android doesn't allow apps to do this." : "This device doesn't support it.";
    return '';
  };
  const doOp = (op: string) => run(() => power(d.id, op));
  const row = powerRows.find((r) => r.op === ask);
  return (
    <div class="stack">
      {!online && has(d.rights, R.Wake) && (d.macs?.length ?? 0) > 0 && (
        <div class="card row"><div class="grow"><div class="strong">Wake {d.name}</div><div class="caption">Sends a Wake-on-LAN signal through a device on the same network.</div></div><Button variant="primary" onClick={() => wake(d.id)} disabled={d.status === 'waking'}><Power size={18} />Wake</Button></div>
      )}
      <div class="card flush">
        {powerRows.map((r) => { const why = reason(r.op); return (
          <button class={`prow ${r.danger ? 'danger' : ''}`} disabled={!!why || busy} onClick={() => (r.confirm && always ? setAsk(r.op) : doOp(r.op))}>
            <span class="pi"><r.icon size={22} /></span>
            <span class="grow"><span class="t3" style={{ display: 'block' }}>{r.title}</span><span class="caption">{why || r.desc}</span></span>
          </button>
        ); })}
      </div>
      {row && (
        <Sheet title={`${row.title} ${d.name}?`} desc={d.sessions > 0 || d.metrics?.user ? 'Anyone using it will lose unsaved work.' : 'Unsaved work on it will be lost.'} onClose={() => setAsk(null)}
          footer={<><Button onClick={() => setAsk(null)}>Cancel</Button><Button variant={row.danger ? 'danger' : 'primary'} loading={busy} onClick={async () => { localStorage.setItem('rouse.askPower', always ? 'yes' : 'no'); await doOp(row.op); setAsk(null); }}>{row.title}</Button></>}>
          <label class="check"><input type="checkbox" checked={always} onChange={(e) => setAlways((e.target as HTMLInputElement).checked)} />Ask every time</label>
        </Sheet>
      )}
    </div>
  );
}

function Chat({ d }: { d: Device }) {
  const { data, loading, error, reload, set } = useLoad<Message[]>(`/api/devices/${d.id}/messages`);
  const [text, setText] = useState('');
  const [busy, run] = useBusy();
  const now = useNow();
  useEffect(() => on((t, x) => { if (t === 'message' && x.id === d.id) set((cur) => [...(cur ?? []).filter((m) => m.id !== x.d.id), x.d]); }), [d.id]);
  useEffect(() => { const el = document.querySelector('.chat'); el?.scrollTo(0, el.scrollHeight); }, [data?.length]);
  const send = (e: Event) => {
    e.preventDefault();
    const t = text.trim();
    if (!t) return;
    run(async () => {
      try { const m = await post<Message>(`/api/devices/${d.id}/messages`, { text: t }); setText(''); set((cur) => [...(cur ?? []).filter((x) => x.id !== m.id), m]); }
      catch (x) { errorToast(x); }
    });
  };
  const msgs = [...(data ?? [])].sort((a, b) => a.ts - b.ts);
  return (
    <div class="card">
      <p class="caption">Messages pop up on {d.name}'s screen. Whoever is there can reply from the Rouse icon.</p>
      {loading ? <Skeleton h={160} /> : error ? <p class="danger-text mt4">{error.message} <a href="javascript:void 0" onClick={reload}>Retry</a></p> : (
        <div class="chat mt4" aria-live="polite">
          {msgs.length === 0 && <p class="muted center">No messages yet. Say hello.</p>}
          {groupByDay(msgs).map((g) => <>
            <div class="caption center">{g.label}</div>
            {g.items.map((m) => <div class={`bubble ${m.fromDevice ? '' : 'me'}`} title={abs(m.ts)}><div class="caption">{m.fromDevice ? `At ${d.name}` : m.userName} · {clock(m.ts)}</div>{m.text}</div>)}
          </>)}
        </div>
      )}
      <form class="row mt4" onSubmit={send}>
        <input class="input grow" placeholder={d.status === 'online' ? `Message ${d.name}` : `${d.name} is offline`} value={text} maxLength={4000} onInput={(e) => setText((e.target as HTMLInputElement).value)} aria-label="Message" disabled={d.status !== 'online'} />
        <Button variant="primary" type="submit" loading={busy} disabled={!text.trim() || d.status !== 'online'} aria-label="Send"><Send size={18} /></Button>
      </form>
      <span class="sr">{now}</span>
    </div>
  );
}
