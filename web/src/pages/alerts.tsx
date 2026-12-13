// Alerts (03 §6.12): rules as sentences, Telegram/Discord channels, history, quiet hours.
import { useEffect, useState } from 'preact/hooks';
import { Plus, Send, Trash, Bell, CircleCheck, CircleExclamationPoint, Pencil } from 'lucide-preact';
import { get, post, patch, del } from '../api/client';
import { me, deviceList, devices, on } from '../api/live';
import type { AlertEvent, Channel, Rule, Settings } from '../api/types';
import { Button, Switch, Sheet, TextField, EmptyState, ErrorState, Skeleton, Banner, Field, Setting } from '../ui/kit';
import { href } from '../lib/router';
import { useLoad, useBusy, useTitle } from '../lib/hooks';
import { toast, errorToast } from '../lib/toast';
import { ago, abs, groupByDay, temp } from '../lib/format';

const metrics: Record<string, { l: string; unit: string; ops: string[]; noValue?: boolean }> = {
  offline: { l: 'is offline', unit: '', ops: ['>'], noValue: true },
  temp_cpu: { l: 'CPU temperature', unit: '°C', ops: ['>'] },
  temp_gpu: { l: 'GPU temperature', unit: '°C', ops: ['>'] },
  disk: { l: 'a disk is fuller than', unit: '%', ops: ['>'] },
  battery: { l: 'battery is below', unit: '%', ops: ['<'] },
  cpu: { l: 'CPU use', unit: '%', ops: ['>'] },
  mem: { l: 'memory use', unit: '%', ops: ['>'] },
  session: { l: 'someone starts a remote session', unit: '', ops: ['='], noValue: true },
  online: { l: 'comes online', unit: '', ops: ['='], noValue: true },
  asleep: { l: 'goes to sleep', unit: '', ops: ['='], noValue: true },
};

export function AlertsPage({ tab }: { tab: string }) {
  useTitle('Alerts');
  const admin = me.value?.role === 'owner' || me.value?.role === 'admin';
  const tabs = [['rules', 'Rules'], ['channels', 'Channels'], ['history', 'History']].filter(([k]) => admin || k === 'history');
  const t = admin ? tab : 'history';
  return (
    <div class="page" style={{ maxWidth: 900 }}>
      <div class="topbar"><h1 class="t1">Alerts</h1></div>
      <nav class="tabs" aria-label="Alerts sections">{tabs.map(([k, l]) => <a href={href('/alerts/' + k)} aria-current={t === k ? 'page' : undefined}>{l}</a>)}</nav>
      {t === 'rules' && <Rules />}
      {t === 'channels' && <Channels />}
      {t === 'history' && <History />}
    </div>
  );
}

function sentence(r: Rule, chans: Channel[]) {
  const m = metrics[r.metric] ?? { l: r.metric, unit: '' };
  const devs = r.devices === 'all' || !Array.isArray(r.devices) ? 'any device' : r.devices.length === 1 ? (devices.value[r.devices[0]]?.name ?? '1 device') : `${r.devices.length} devices`;
  const val = m.noValue ? '' : ` ${r.op === '<' ? 'below' : 'above'} ${m.unit === '°C' ? temp(r.threshold) : r.threshold + m.unit}`.replace(/ (fuller than|below) (above|below)/, ' $1');
  const what = r.metric === 'disk' || r.metric === 'battery' ? `${m.l} ${r.threshold}%` : `${m.l}${val}`;
  const dur = r.forSeconds >= 60 ? ` for ${Math.round(r.forSeconds / 60)} min` : '';
  const to = !r.channels?.length ? (chans.length ? 'every channel' : 'nowhere yet') : r.channels.map((id) => chans.find((c) => c.id === id)?.name ?? '?').join(' and ');
  return <>When <b>{devs}</b> {r.metric === 'offline' || r.metric === 'online' || r.metric === 'asleep' || r.metric === 'session' ? <b>{m.l}</b> : <>has <b>{what}</b></>}<b>{dur}</b>, notify <b>{to}</b>.</>;
}

function Rules() {
  const rules = useLoad<Rule[]>('/api/alerts/rules');
  const chans = useLoad<Channel[]>('/api/alerts/channels');
  const settings = useLoad<Settings>('/api/settings');
  const [edit, setEdit] = useState<Rule | null>(null);
  const toggle = async (r: Rule, enabled: boolean) => {
    rules.set((rs) => rs!.map((x) => (x.id === r.id ? { ...x, enabled } : x)));
    try { await patch(`/api/alerts/rules/${r.id}`, { ...r, enabled }); } catch (e) { errorToast(e); rules.reload(); }
  };
  if (rules.error) return <ErrorState error={rules.error} onRetry={rules.reload} />;
  const cs = chans.data ?? [];
  return (
    <div class="stack-lg">
      {!chans.loading && cs.length === 0 && <Banner kind="warn" title="No channels yet" action={<Button size="s" variant="primary" href={href('/alerts/channels')}>Connect</Button>}>Connect Telegram or Discord so alerts can reach you.</Banner>}
      <section class="card flush">
        {!rules.data ? <div style={{ padding: 16 }}><Skeleton h={160} /></div> : rules.data.map((r) => (
          <div class="item row" style={{ padding: '12px 16px', borderTop: '1px solid var(--border)' }}>
            <div class="grow"><div class="strong">{r.name}</div><div class="caption">{sentence(r, cs)}</div></div>
            <Button variant="icon" size="s" aria-label={`Edit ${r.name}`} onClick={() => setEdit(r)}><Pencil size={18} /></Button>
            <Switch label={r.name} checked={r.enabled} onChange={(v) => toggle(r, v)} />
          </div>
        ))}
      </section>
      <div class="row end"><Button onClick={() => setEdit({ id: '', name: '', metric: 'cpu', op: '>', threshold: 90, forSeconds: 300, devices: 'all', channels: [], enabled: true, notifyResolved: true, builtin: '' })}><Plus size={18} />New rule</Button></div>
      {settings.data && <QuietHours s={settings.data} />}
      {edit && <RuleSheet r={edit} chans={cs} close={() => setEdit(null)} saved={() => { setEdit(null); rules.reload(); }} />}
    </div>
  );
}

function RuleSheet({ r, chans, close, saved }: { r: Rule; chans: Channel[]; close: () => void; saved: () => void }) {
  const [v, setV] = useState<Rule>(r);
  const [busy, run] = useBusy();
  const m = metrics[v.metric];
  const all = v.devices === 'all' || !Array.isArray(v.devices);
  const devs = all ? [] : (v.devices as string[]);
  const save = () => run(async () => {
    try { r.id ? await patch(`/api/alerts/rules/${r.id}`, v) : await post('/api/alerts/rules', v); toast('Rule saved'); saved(); } catch (e) { errorToast(e); }
  });
  const remove = () => run(async () => { try { await del(`/api/alerts/rules/${r.id}`); toast('Rule deleted'); saved(); } catch (e) { errorToast(e); } });
  return (
    <Sheet title={r.id ? 'Edit rule' : 'New rule'} onClose={close} wide
      footer={<>{r.id && !r.builtin && <Button variant="danger" onClick={remove}><Trash size={18} />Delete</Button>}<Button onClick={close}>Cancel</Button><Button variant="primary" loading={busy} onClick={save}>Save rule</Button></>}>
      <div class="stack">
        <p class="muted">{sentence(v, chans)}</p>
        <TextField label="Name" value={v.name} onInput={(name) => setV({ ...v, name })} placeholder="CPU busy" />
        <Field label="When">
          {(id) => <select id={id} class="input" value={v.metric} disabled={!!r.builtin} onChange={(e) => { const k = (e.target as HTMLSelectElement).value; setV({ ...v, metric: k, op: metrics[k].ops[0] }); }}>
            {Object.entries(metrics).map(([k, x]) => <option value={k}>{k === 'offline' || k === 'online' || k === 'asleep' || k === 'session' ? `A device ${x.l}` : `${x.l[0].toUpperCase()}${x.l.slice(1)}`}</option>)}
          </select>}
        </Field>
        {!m.noValue && <TextField label={`Threshold (${m.unit === '°C' ? '°C' : m.unit})`} type="number" value={String(v.threshold)} onInput={(t) => setV({ ...v, threshold: Number(t) })} />}
        {v.metric !== 'session' && v.metric !== 'online' && v.metric !== 'asleep' && (
          <TextField label="For at least (minutes)" type="number" value={String(Math.round(v.forSeconds / 60))} onInput={(t) => setV({ ...v, forSeconds: Math.max(0, Number(t)) * 60 })} hint="Short spikes are ignored." />
        )}
        <Field label="Devices">
          {(id) => <select id={id} class="input" value={all ? 'all' : 'some'} onChange={(e) => setV({ ...v, devices: (e.target as HTMLSelectElement).value === 'all' ? 'all' : [] })}><option value="all">Any device</option><option value="some">Only these devices…</option></select>}
        </Field>
        {!all && <div class="rights">{deviceList.value.map((d) => <label class="check"><input type="checkbox" checked={devs.includes(d.id)} onChange={(e) => setV({ ...v, devices: (e.target as HTMLInputElement).checked ? [...devs, d.id] : devs.filter((x) => x !== d.id) })} />{d.name}</label>)}</div>}
        <div class="field"><span class="label">Send to</span>
          {chans.length === 0 ? <span class="hint">No channels yet. <a href={href('/alerts/channels')}>Connect one</a>.</span> :
            <div class="rights">{chans.map((c) => <label class="check"><input type="checkbox" checked={!v.channels?.length || v.channels.includes(c.id)} onChange={(e) => { const cur = v.channels?.length ? v.channels : chans.map((x) => x.id); const n = (e.target as HTMLInputElement).checked ? [...cur, c.id] : cur.filter((x) => x !== c.id); setV({ ...v, channels: n.length === chans.length ? [] : n }); }} />{c.name}</label>)}</div>}
        </div>
        {m.ops[0] !== '=' && <label class="check"><input type="checkbox" checked={v.notifyResolved} onChange={(e) => setV({ ...v, notifyResolved: (e.target as HTMLInputElement).checked })} />Also tell me when it's back to normal</label>}
      </div>
    </Sheet>
  );
}

function QuietHours({ s }: { s: Settings }) {
  const [q, setQ] = useState(s.quietHours);
  const save = async (n: typeof q) => { setQ(n); try { await patch('/api/settings', { quietHours: n }); } catch (e) { errorToast(e); } };
  return (
    <section class="card">
      <Setting title="Quiet hours" desc="No alerts during these hours, except devices going offline or overheating.">
        <Switch label="Quiet hours" checked={q.enabled} onChange={(enabled) => save({ ...q, enabled })} />
      </Setting>
      {q.enabled && <div class="row wrap mt2">
        <label class="field"><span class="label">From</span><input class="input" type="time" value={q.start} onChange={(e) => save({ ...q, start: (e.target as HTMLInputElement).value })} /></label>
        <label class="field"><span class="label">To</span><input class="input" type="time" value={q.end} onChange={(e) => save({ ...q, end: (e.target as HTMLInputElement).value })} /></label>
      </div>}
    </section>
  );
}

function Channels() {
  const chans = useLoad<Channel[]>('/api/alerts/channels');
  const [wiz, setWiz] = useState<null | { kind: 'telegram' | 'discord'; c?: Channel }>(null);
  const [testing, setTesting] = useState('');
  const test = async (c: Channel) => {
    setTesting(c.id);
    try { await post(`/api/alerts/channels/${c.id}/test`); toast(`Test sent to ${c.name}. Check ${c.kind === 'telegram' ? 'Telegram' : 'Discord'}.`); }
    catch (e) { errorToast(e); } finally { setTesting(''); }
  };
  const remove = async (c: Channel) => { try { await del(`/api/alerts/channels/${c.id}`); toast(`${c.name} removed`); chans.reload(); } catch (e) { errorToast(e); } };
  if (chans.error) return <ErrorState error={chans.error} onRetry={chans.reload} />;
  return (
    <div class="stack-lg">
      <div class="grid g2">
        <ChannelCard kind="telegram" title="Telegram" desc="Messages from your own Telegram bot. Free, works everywhere." onAdd={() => setWiz({ kind: 'telegram' })} />
        <ChannelCard kind="discord" title="Discord" desc="Posts in a channel of your Discord server through a webhook." onAdd={() => setWiz({ kind: 'discord' })} />
      </div>
      <section>
        <h2 class="t3" style={{ marginBottom: 12 }}>Connected</h2>
        {!chans.data ? <Skeleton h={80} /> : chans.data.length === 0 ? <div class="card"><p class="muted">Nothing connected yet. Pick Telegram or Discord above.</p></div> : (
          <div class="card flush list">{chans.data.map((c) => (
            <div class="item">
              <Bell size={20} class="faint" />
              <div class="grow"><div class="strong">{c.name}</div><div class="caption">{c.kind === 'telegram' ? 'Telegram' : 'Discord'}{c.config.chatName ? ` · ${c.config.chatName}` : ''}</div></div>
              <Button size="s" loading={testing === c.id} onClick={() => test(c)}><Send size={16} />Send test</Button>
              <Button variant="icon" size="s" aria-label={`Edit ${c.name}`} onClick={() => setWiz({ kind: c.kind, c })}><Pencil size={18} /></Button>
              <Button variant="icon" size="s" aria-label={`Remove ${c.name}`} onClick={() => remove(c)}><Trash size={18} /></Button>
            </div>
          ))}</div>
        )}
      </section>
      {wiz?.kind === 'telegram' && <TelegramWizard c={wiz.c} close={() => setWiz(null)} done={() => { setWiz(null); chans.reload(); }} />}
      {wiz?.kind === 'discord' && <DiscordWizard c={wiz.c} close={() => setWiz(null)} done={() => { setWiz(null); chans.reload(); }} />}
    </div>
  );
}

function ChannelCard({ title, desc, onAdd }: { kind: string; title: string; desc: string; onAdd: () => void }) {
  return <div class="card col"><h3 class="t3">{title}</h3><p class="caption grow">{desc}</p><div><Button variant="primary" onClick={onAdd}><Plus size={18} />Connect {title}</Button></div></div>;
}

function TelegramWizard({ c, close, done }: { c?: Channel; close: () => void; done: () => void }) {
  const [step, setStep] = useState(c ? 1 : 0);
  const [tok, setTok] = useState(c ? '••••••••' : '');
  const [chats, setChats] = useState<{ id: string; name: string; type: string }[] | null>(null);
  const [chat, setChat] = useState(c?.config.chatId ?? '');
  const [name, setName] = useState(c?.name ?? 'Telegram');
  const [err, setErr] = useState('');
  const [busy, run] = useBusy();
  const find = () => run(async () => {
    setErr('');
    if (tok.startsWith('•')) { setStep(2); return; }
    try { const cs = await post<typeof chats>('/api/alerts/telegram/chats', { botToken: tok }); setChats(cs); if (cs?.length === 1) setChat(cs[0].id); setStep(2); }
    catch (e) { setErr((e as Error).message); }
  });
  const save = () => run(async () => {
    const chatName = chats?.find((x) => x.id === chat)?.name ?? c?.config.chatName ?? '';
    const body = { kind: 'telegram', name, enabled: true, config: { botToken: tok, chatId: chat, chatName } };
    try {
      const saved = c ? await patch<Channel>(`/api/alerts/channels/${c.id}`, body) : await post<Channel>('/api/alerts/channels', body);
      await post(`/api/alerts/channels/${saved.id}/test`).then(() => toast('Connected. A test message is on its way.')).catch((e) => errorToast(e));
      done();
    } catch (e) { setErr((e as Error).message); }
  });
  return (
    <Sheet title="Connect Telegram" onClose={close} wide
      footer={step === 0 ? <Button variant="primary" onClick={() => setStep(1)}>I have a token</Button>
        : step === 1 ? <><Button onClick={() => setStep(0)}>Back</Button><Button variant="primary" loading={busy} disabled={tok.length < 20} onClick={find}>Next</Button></>
        : <><Button onClick={() => setStep(1)}>Back</Button><Button variant="primary" loading={busy} disabled={!chat} onClick={save}>Save and send test</Button></>}>
      {step === 0 && <ol class="col gap2" style={{ paddingLeft: 20, margin: 0 }}>
        <li>In Telegram, open a chat with <b>@BotFather</b>.</li>
        <li>Send <span class="mono">/newbot</span> and follow the steps. Any name works, like "My Rouse".</li>
        <li>BotFather replies with a <b>token</b> (it looks like <span class="mono">123456:ABC-…</span>). Copy it.</li>
        <li>Open your new bot and press <b>Start</b> (or send it any message), so it's allowed to message you.</li>
      </ol>}
      {step === 1 && <div class="stack">
        <TextField label="Bot token" mono value={tok} onInput={setTok} placeholder="123456789:ABCdef…" error={err || null} hint="Stored encrypted on your Hub. Never shown again." autoComplete="off" />
        <p class="caption">Didn't press Start in your bot yet? Do it now, then press Next.</p>
      </div>}
      {step === 2 && <div class="stack">
        {chats && chats.length === 0 && <Banner kind="warn" title="No chats found yet">Send any message to your bot in Telegram, then <a href="javascript:void 0" onClick={find}>look again</a>.</Banner>}
        {chats && chats.length > 0 && <div class="field"><span class="label">Send alerts to</span>{chats.map((x) => <label class="check"><input type="radio" name="chat" checked={chat === x.id} onChange={() => setChat(x.id)} />{x.name} <span class="caption">({x.type})</span></label>)}</div>}
        {!chats && <TextField label="Chat ID" mono value={chat} onInput={setChat} />}
        <TextField label="Name in Rouse" value={name} onInput={setName} />
        {err && <p class="danger-text">{err}</p>}
      </div>}
    </Sheet>
  );
}

function DiscordWizard({ c, close, done }: { c?: Channel; close: () => void; done: () => void }) {
  const [url, setUrl] = useState(c ? '••••••••' : '');
  const [name, setName] = useState(c?.name ?? 'Discord');
  const [err, setErr] = useState('');
  const [busy, run] = useBusy();
  const ok = url.startsWith('•') || /^https:\/\/(discord|discordapp)\.com\/api\/webhooks\//.test(url.trim());
  const save = () => run(async () => {
    const body = { kind: 'discord', name, enabled: true, config: { webhookUrl: url } };
    try {
      const saved = c ? await patch<Channel>(`/api/alerts/channels/${c.id}`, body) : await post<Channel>('/api/alerts/channels', body);
      await post(`/api/alerts/channels/${saved.id}/test`).then(() => toast('Connected. A test message is on its way.')).catch((e) => errorToast(e));
      done();
    } catch (e) { setErr((e as Error).message); }
  });
  return (
    <Sheet title="Connect Discord" onClose={close} wide footer={<><Button onClick={close}>Cancel</Button><Button variant="primary" loading={busy} disabled={!ok} onClick={save}>Save and send test</Button></>}>
      <div class="stack">
        <ol class="col gap2" style={{ paddingLeft: 20, margin: 0 }}>
          <li>In Discord, open your server's <b>Server Settings → Integrations → Webhooks</b>.</li>
          <li>Click <b>New Webhook</b>, pick the channel for alerts, then <b>Copy Webhook URL</b>.</li>
          <li>Paste it below.</li>
        </ol>
        <TextField label="Webhook URL" mono value={url} onInput={setUrl} placeholder="https://discord.com/api/webhooks/…" error={err || (url && !ok ? 'That isn\'t a Discord webhook link.' : null)} hint="Stored encrypted on your Hub." autoComplete="off" />
        <TextField label="Name in Rouse" value={name} onInput={setName} />
      </div>
    </Sheet>
  );
}

function History() {
  const [items, setItems] = useState<AlertEvent[] | null>(null);
  const [err, setErr] = useState<Error | null>(null);
  const load = () => { setErr(null); get<AlertEvent[]>('/api/alerts/history').then(setItems).catch(setErr); };
  useEffect(load, []);
  useEffect(() => on((t, x) => { if (t === 'alert') setItems((xs) => (xs ? [x.d, ...xs.filter((e) => e.id !== x.d.id)] : xs)); }), []);
  if (err) return <ErrorState error={err} onRetry={load} />;
  if (!items) return <Skeleton h={200} />;
  if (!items.length) return <EmptyState title="All quiet" text="When an alert fires or clears, it shows up here." />;
  return (
    <div>{groupByDay(items).map((g) => (
      <section>
        <h2 class="micro day">{g.label}</h2>
        <div class="card" style={{ padding: '0 16px' }}>{g.items.map((e) => (
          <div class="tl-row">
            <span class={`tl-ico ${e.state === 'firing' ? 'bad' : 'good'}`}>{e.state === 'firing' ? <CircleExclamationPoint size={16} /> : <CircleCheck size={16} />}</span>
            <div class="grow"><div>{e.message}</div><div class="caption" title={abs(e.ts)}>{ago(e.ts)}{e.delivered && ` · sent to ${e.delivered}`}</div></div>
          </div>
        ))}</div>
      </section>
    ))}</div>
  );
}
