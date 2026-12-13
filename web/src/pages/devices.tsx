// Home: Devices (03 §6.3).
import { useEffect, useState } from 'preact/hooks';
import { Plus, SquareTerminal, FolderOpen, Power, Settings, MessageSquare, Search } from 'lucide-preact';
import { deviceList, link, retryIn, reconnectNow, watch } from '../api/live';
import type { Device } from '../api/types';
import { R, has } from '../api/types';
import { me } from '../api/live';
import { Button, EmptyState, StatusPill, DeviceIcon, MiniMeter, Menu, Banner } from '../ui/kit';
import { WakeAction } from '../ui/wake';
import { WhySheet } from './why';
import { go, href } from '../lib/router';
import { ago, temp, tempWord } from '../lib/format';
import { useNow, useTitle } from '../lib/hooks';
import { needsAwake } from '../lib/actions';

type Filter = '' | 'online' | 'asleep' | 'offline' | 'alert';

export function DevicesPage() {
  useTitle('Devices');
  const [filter, setFilter] = useState<Filter>('');
  const [q, setQ] = useState('');
  const now = useNow();
  const all = deviceList.value;
  useEffect(() => { watch([]); }, []);
  const isAdmin = me.value?.role === 'owner' || me.value?.role === 'admin';
  const canAdd = isAdmin || all.some((d) => has(d.rights, R.Manage));
  const alerting = (d: Device) => !!d.metrics && ((d.metrics.tempCpu ?? 0) > 85 || (d.metrics.tempGpu ?? 0) > 85 || (d.metrics.disks ?? []).some((x) => x.total && x.used / x.total > 0.95));
  const counts = {
    online: all.filter((d) => d.status === 'online').length,
    asleep: all.filter((d) => d.status === 'asleep').length,
    offline: all.filter((d) => d.status === 'offline').length,
    alert: all.filter(alerting).length,
  };
  const ql = q.trim().toLowerCase();
  const shown = all.filter((d) => (!filter || (filter === 'alert' ? alerting(d) : d.status === filter)) &&
    (!ql || d.name.toLowerCase().includes(ql) || (d.tags ?? []).some((t) => t.toLowerCase().includes(ql)) || d.hostname.toLowerCase().includes(ql)));
  const agents = shown.filter((d) => !d.wakeOnly);
  const wakeOnly = shown.filter((d) => d.wakeOnly);
  const chip = (f: Filter, n: number, label: string, color: string) => n > 0 && (
    <button class="chip" aria-pressed={filter === f} onClick={() => setFilter(filter === f ? '' : f)}><span class="dot" style={{ background: color }} />{n} {label}</button>
  );
  return (
    <div class="page">
      <div class="topbar">
        <h1 class="t1">Devices</h1>
        {canAdd && <>
          <Button variant="primary" class="hide-sm" onClick={() => go('/add')}><Plus size={18} />Add device</Button>
          <Button variant="icon" class="only-sm" aria-label="Add device" onClick={() => go('/add')}><Plus size={22} /></Button>
        </>}
      </div>
      {link.value !== 'open' && (
        <Banner kind="warn" title="Can't reach your Hub" action={<Button size="s" onClick={reconnectNow}>Retry</Button>}>
          Check that it's on and connected to Tailscale. Retrying in {retryIn.value} s.
        </Banner>
      )}
      <div class="row wrap gap2" style={{ marginBottom: 16 }}>
        {chip('online', counts.online, 'online', 'var(--online)')}
        {chip('asleep', counts.asleep, 'asleep', 'var(--asleep)')}
        {chip('offline', counts.offline, 'offline', 'var(--offline)')}
        {chip('alert', counts.alert, counts.alert === 1 ? 'alert' : 'alerts', 'var(--danger)')}
        {all.length > 6 && (
          <label class="row gap2 grow" style={{ minWidth: 180, maxWidth: 320, marginLeft: 'auto' }}>
            <Search size={18} class="faint" /><span class="sr">Search devices</span>
            <input class="input" style={{ minHeight: 36 }} placeholder="Search by name or tag" value={q} onInput={(e) => setQ((e.target as HTMLInputElement).value)} />
          </label>
        )}
      </div>
      <div class="grid cards">{agents.map((d) => <DeviceCard d={d} now={now} key={d.id} />)}</div>
      {all.length <= 1 && !filter && (
        <EmptyState title="Let's add your first device." text="Install Rouse on a computer or phone and it shows up here, ready to wake, watch and control."
          action={canAdd && <Button variant="primary" size="l" onClick={() => go('/add')}><Plus size={18} />Add device</Button>} />
      )}
      {shown.length === 0 && all.length > 1 && <p class="muted center mt6">No devices match. <a href="#/" onClick={() => { setFilter(''); setQ(''); }}>Show all</a></p>}
      {wakeOnly.length > 0 && <>
        <div class="section-title"><h2 class="t3">Wake-only devices</h2></div>
        <div class="grid cards">{wakeOnly.map((d) => <DeviceCard d={d} now={now} key={d.id} />)}</div>
      </>}
      <WhySheet />
    </div>
  );
}

export function DeviceCard({ d, now }: { d: Device; now: number }) {
  const m = d.metrics;
  const online = d.status === 'online';
  const third = m?.battery ? { label: 'Battery', v: m.battery.pct, text: `${Math.round(m.battery.pct)}%`, word: m.battery.charging ? 'charging' : '' }
    : (m?.tempCpu ?? m?.tempGpu) != null ? { label: m?.tempGpu != null && d.capabilities.gpu ? 'GPU temp' : 'CPU temp', v: Math.min(100, (m?.tempGpu ?? m?.tempCpu)!), text: temp(m?.tempGpu ?? m?.tempCpu), word: tempWord(m?.tempGpu ?? m?.tempCpu) }
    : m?.gpu?.pct != null ? { label: 'GPU', v: m.gpu.pct, text: undefined, word: '' }
    : { label: 'Disk', v: m?.disks?.[0] ? (m.disks[0].used / m.disks[0].total) * 100 : null, text: undefined, word: '' };
  const open = () => go('/d/' + d.id);
  const act = (tab: string) => () => { if (tab !== 'settings' && needsAwake(d.id)) return; go(`/d/${d.id}/${tab}`); };
  return (
    <article class="card dcard click" onClick={open} aria-label={d.name}>
      <div class="row">
        <DeviceIcon d={d} />
        <div class="grow">
          <h3 class="t3 trunc"><a href={href('/d/' + d.id)} onClick={(e) => e.stopPropagation()} style={{ color: 'inherit' }}>{d.name}</a></h3>
          <div class="caption trunc">{d.isHub ? 'Hub · ' : ''}{d.os || d.platform || (d.wakeOnly ? 'Wake-only' : '')}</div>
        </div>
        <StatusPill d={d} />
      </div>
      {online && m ? (
        <div class="stats">
          <MiniMeter label="CPU" value={m.cpu} />
          <MiniMeter label="RAM" value={m.memTotal ? (m.memUsed / m.memTotal) * 100 : null} />
          <MiniMeter label={third.label} value={third.v} text={third.text} word={third.word} />
        </div>
      ) : (
        <div class="caption" title={d.lastSeen ? new Date(d.lastSeen).toLocaleString() : ''}>
          {d.blocked ? 'Disconnected for safety. It cannot be controlled until you reconnect it.' : d.wakeOnly ? (d.status === 'online' ? 'Answering on the network' : 'Wake-only device') : `Last seen ${ago(d.lastSeen, now)}`}
        </div>
      )}
      {(d.tags?.length ?? 0) > 0 && <div class="row wrap gap1">{d.tags!.slice(0, 4).map((t) => <span class="tag">{t}</span>)}</div>}
      <div class="foot">
        <div class="grow"><WakeAction d={d} /></div>
        <Menu label={`More actions for ${d.name}`}>
          {has(d.rights, R.Terminal) && d.capabilities?.terminal && <button role="menuitem" onClick={act('terminal')}><SquareTerminal size={18} />Terminal</button>}
          {has(d.rights, R.Files) && d.capabilities?.files && <button role="menuitem" onClick={act('files')}><FolderOpen size={18} />Files</button>}
          {has(d.rights, R.Message) && d.capabilities?.message && <button role="menuitem" onClick={act('chat')}><MessageSquare size={18} />Message</button>}
          {(has(d.rights, R.Power) || has(d.rights, R.Wake)) && <button role="menuitem" onClick={() => go(`/d/${d.id}/power`)}><Power size={18} />Power</button>}
          <button role="menuitem" onClick={() => go(`/d/${d.id}/settings`)}><Settings size={18} />Settings</button>
        </Menu>
      </div>
    </article>
  );
}
