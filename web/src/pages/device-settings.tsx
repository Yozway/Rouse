// Device settings: name, icon, tags, notes, group, privacy, wake, disconnect.
import { useEffect, useState } from 'preact/hooks';
import { ShieldOff, ShieldCheck, Trash, CircleArrowUp, X, RefreshCw } from 'lucide-preact';
import type { Device, Group, UpdateInfo } from '../api/types';
import { R, has } from '../api/types';
import { patch, post, del, get, peerMode } from '../api/client';
import { me } from '../api/live';
import { Button, Switch, Setting, Sheet, TextField, Banner, Field } from '../ui/kit';
import { deviceIcons, iconLabels } from '../ui/icons';
import { toast, errorToast } from '../lib/toast';
import { useBusy } from '../lib/hooks';
import { go } from '../lib/router';
import { formatMAC, updateNote } from '../lib/format';

export function DeviceSettings({ d }: { d: Device }) {
  const manage = has(d.rights, R.Manage);
  const [name, setName] = useState(d.name);
  const [notes, setNotes] = useState(d.notes ?? '');
  const [tag, setTag] = useState('');
  const [groups, setGroups] = useState<Group[]>([]);
  const [confirm, setConfirm] = useState<'block' | 'remove' | null>(null);
  const [busy, run] = useBusy();
  const [upd, setUpd] = useState<UpdateInfo | null>(null);
  const latest = upd?.latest ?? '';
  const [checking, setChecking] = useState(false);
  const checkNow = async () => { setChecking(true); try { setUpd(await get<UpdateInfo>('/api/update?refresh=1')); } catch (e) { errorToast(e); } finally { setChecking(false); } };
  useEffect(() => { setName(d.name); setNotes(d.notes ?? ''); }, [d.id]);
  useEffect(() => { if (manage) get<Group[]>('/api/groups').then(setGroups).catch(() => {}); get<UpdateInfo>('/api/update').then(setUpd).catch(() => {}); }, [d.id]);
  const save = async (body: Partial<Device> & Record<string, unknown>, msg = 'Saved') => {
    try { await patch(`/api/devices/${d.id}`, body); toast(msg); } catch (e) { errorToast(e); }
  };
  const tags = d.tags ?? [];
  const outdated = latest && d.version && d.version !== 'dev' && d.version.replace(/^v/, '') !== latest;
  if (!manage) {
    return (
      <div class="card"><p class="muted">Only people who can manage this device's group can change its settings.</p>
        {d.notes && <><h2 class="t3 mt4">Notes</h2><p style={{ whiteSpace: 'pre-wrap' }}>{d.notes}</p></>}
      </div>
    );
  }
  return (
    <div class="stack-lg" style={{ maxWidth: 760 }}>
      <section class="card stack">
        <h2 class="t3">General</h2>
        <form class="row top" onSubmit={(e) => { e.preventDefault(); if (name.trim() && name !== d.name) save({ name: name.trim() }, 'Renamed'); }}>
          <div class="grow"><TextField label="Name" value={name} onInput={setName} maxLength={60} /></div>
          <Button type="submit" style={{ marginTop: 25 }} disabled={!name.trim() || name === d.name}>Save</Button>
        </form>
        <div class="field">
          <span class="label">Icon</span>
          <div class="row wrap gap2" role="radiogroup" aria-label="Icon">
            {Object.entries(deviceIcons).map(([k, I]) => (
              <button type="button" class="chip" role="radio" aria-checked={d.icon === k} aria-pressed={d.icon === k} title={iconLabels[k]} aria-label={iconLabels[k]} style={{ width: 48, height: 48, justifyContent: 'center', padding: 0 }} onClick={() => save({ icon: k })}><I size={20} /></button>
            ))}
          </div>
        </div>
        <div class="field">
          <span class="label">Tags</span>
          <div class="row wrap gap2">
            {tags.map((t) => <span class="tag">{t}<button class="btn icon s" style={{ '--h': '20px' } as any} aria-label={`Remove tag ${t}`} onClick={() => save({ tags: tags.filter((x) => x !== t) })}><X size={12} /></button></span>)}
            <form class="row gap2" onSubmit={(e) => { e.preventDefault(); const t = tag.trim(); if (t && !tags.includes(t)) { save({ tags: [...tags, t] }); setTag(''); } }}>
              <input class="input" style={{ minHeight: 36, width: 160 }} placeholder="Add a tag" value={tag} maxLength={30} onInput={(e) => setTag((e.target as HTMLInputElement).value)} aria-label="New tag" />
            </form>
          </div>
          <span class="hint">Tags help you filter devices and pick targets for scripts, like "office" or "gaming".</span>
        </div>
        <Field label="Notes" hint="Only people who manage this device see notes.">
          {(id, h) => <textarea id={id} aria-describedby={h} class="input" value={notes} maxLength={10000} onInput={(e) => setNotes((e.target as HTMLTextAreaElement).value)} onBlur={() => notes !== (d.notes ?? '') && save({ notes }, 'Notes saved')} />}
        </Field>
        {groups.length > 1 && (
          <Field label="Group" hint="Groups decide who can see and control this device.">
            {(id) => <select id={id} class="input" value={d.groupId} onChange={(e) => save({ groupId: (e.target as HTMLSelectElement).value }, 'Moved')}>{groups.map((g) => <option value={g.id}>{g.name}</option>)}</select>}
          </Field>
        )}
      </section>

      {!d.wakeOnly && (
        <section class="card">
          <h2 class="t3">Privacy and control</h2>
          <p class="caption">The device's own settings win: if someone at {d.name} turns control off from the Rouse icon, it stays off.</p>
          <Setting title="Allow remote control" desc="Remote desktop, terminal, files and power actions. Monitoring keeps working when this is off.">
            <Switch label="Allow remote control" checked={d.allowControl} onChange={(v) => save({ allowControl: v }, v ? 'Remote control allowed' : 'Remote control turned off')} />
          </Setting>
          <Setting title="Ask before remote control" desc={`Someone at ${d.name} must accept each session. If nobody answers in 30 seconds, it's refused.`}>
            <Switch label="Ask before remote control" checked={d.askConsent} onChange={(v) => save({ askConsent: v })} />
          </Setting>
          <Setting title="Pause Rouse" desc="Turns off everything except basic status, until you turn it back on.">
            <Switch label="Pause Rouse" checked={d.paused} onChange={(v) => save({ paused: v }, v ? 'Paused' : 'Resumed')} />
          </Setting>
          {(d.devicePrivacy && (!d.devicePrivacy.allowControl || d.devicePrivacy.askConsent || d.devicePrivacy.paused)) && (
            <Banner kind="info" title="Set on the device">
              {[!d.devicePrivacy.allowControl && 'remote control is off', d.devicePrivacy.askConsent && 'it asks before each session', d.devicePrivacy.paused && 'Rouse is paused'].filter(Boolean).join(', ')}.
            </Banner>
          )}
        </section>
      )}

      <WakeSettings d={d} save={save} />

      {!d.wakeOnly && d.version && (
        <section class="card">
          <h2 class="t3">Rouse on this device</h2>
          <Setting title={`Version ${d.version}`} desc={outdated ? `Version ${latest} is available.` : updateNote(upd)}>
            {!outdated && upd?.enabled && <Button loading={checking} onClick={checkNow}><RefreshCw size={18} />Check now</Button>}
            {outdated && <Button disabled={d.status !== 'online'} loading={busy} onClick={() => run(async () => { try { await post(`/api/devices/${d.id}/update`); toast('Updating. It will reconnect in a moment.'); } catch (e) { errorToast(e); } })}><CircleArrowUp size={18} />Update</Button>}
          </Setting>
          {d.capabilities?.autoUpdate !== undefined && (
            <Setting title="Update automatically" desc="Installs new versions between 2 and 5 AM (this device's time), only when nobody is connected. Each update shows in Activity.">
              <Switch label="Update automatically" checked={!!d.capabilities.autoUpdate} disabled={d.status !== 'online' || !manage}
                onChange={(on) => run(async () => { try { await post(`/api/devices/${d.id}/autoupdate`, { on }); toast(on ? 'Automatic updates on' : 'Automatic updates off'); } catch (e) { errorToast(e); } })} />
            </Setting>
          )}
        </section>
      )}

      <section class="card" style={{ borderColor: 'color-mix(in srgb, var(--danger) 35%, var(--border))' }}>
        <h2 class="t3">Safety</h2>
        {!d.isHub && (
          <Setting title={d.blocked ? 'Reconnect this device' : 'Disconnect this device'}
            desc={d.blocked ? 'Lets it reach the Hub again. Control still follows the switches above.' : 'Use this if something looks wrong. It ends every session at once and the device can no longer be controlled or reach the Hub.'}>
            {d.blocked ? <Button onClick={() => run(async () => { try { await post(`/api/devices/${d.id}/block`, { blocked: false }); toast('Reconnected'); } catch (e) { errorToast(e); } })}><ShieldCheck size={18} />Reconnect</Button>
              : <Button variant="danger" onClick={() => setConfirm('block')}><ShieldOff size={18} />Disconnect</Button>}
          </Setting>
        )}
        {!d.isHub && (me.value?.role === 'owner' || me.value?.role === 'admin' || manage) && (
          <Setting title={d.peer ? 'Forget this device' : 'Remove from Rouse'} desc={d.peer ? "Deletes its history here. It shows up again while Rouse runs on it; to keep it out, disconnect it instead." : "Deletes it and its history from the Hub. To add it again you'll need a new code."}>
            <Button variant="danger" onClick={() => setConfirm('remove')}><Trash size={18} />{d.peer ? 'Forget' : 'Remove'}</Button>
          </Setting>
        )}
        {d.isHub && <p class="caption">{peerMode.value ? 'This is the device you opened Rouse on.' : 'This is the Hub itself.'} To stop controlling it, turn off "Allow remote control" above.</p>}
      </section>

      {confirm === 'block' && (
        <Sheet title={`Disconnect ${d.name}?`} desc="All remote sessions end now, and nobody can control it until you reconnect it here. Monitoring stops too." onClose={() => setConfirm(null)}
          footer={<><Button onClick={() => setConfirm(null)}>Cancel</Button><Button variant="danger" loading={busy} onClick={() => run(async () => { try { await post(`/api/devices/${d.id}/block`, { blocked: true }); toast(`${d.name} is disconnected`); setConfirm(null); } catch (e) { errorToast(e); } })}>Disconnect {d.name}</Button></>} />
      )}
      {confirm === 'remove' && (
        <Sheet title={`Remove ${d.name}?`} desc="This deletes the device, its charts and its power history from the Hub. Rouse stays installed on the device until you uninstall it." onClose={() => setConfirm(null)}
          footer={<><Button onClick={() => setConfirm(null)}>Cancel</Button><Button variant="danger" loading={busy} onClick={() => run(async () => { try { await del(`/api/devices/${d.id}`); toast(`${d.name} removed`); go('/'); } catch (e) { errorToast(e); } })}>Remove {d.name}</Button></>} />
      )}
    </div>
  );
}

function WakeSettings({ d, save }: { d: Device; save: (b: Record<string, unknown>, m?: string) => Promise<void> }) {
  const [mac, setMac] = useState((d.macs ?? []).join(', '));
  const [ip, setIp] = useState(d.wakeIp ?? '');
  const [ports, setPorts] = useState((d.wakePorts ?? []).join(', '));
  useEffect(() => { setMac((d.macs ?? []).join(', ')); setIp(d.wakeIp ?? ''); setPorts((d.wakePorts ?? []).join(', ')); }, [d.id]);
  const macs = mac.split(/[,\s]+/).filter(Boolean);
  const bad = macs.some((m) => !/^([0-9A-F]{2}[:-]){5}[0-9A-F]{2}$/i.test(m));
  return (
    <section class="card stack">
      <h2 class="t3">Wake-on-LAN</h2>
      <p class="caption">Rouse learns the network card address automatically. Change it only if wake doesn't work.</p>
      <TextField label="Network card address (MAC)" mono value={mac} onInput={(v) => setMac(v.includes(',') ? v : formatMAC(v))} placeholder="AA:BB:CC:DD:EE:FF" error={mac && bad ? 'That doesn\'t look like a MAC address (six pairs like AA:BB:CC:DD:EE:FF).' : null} />
      {d.wakeOnly && <>
        <TextField label="IP address for status checks" value={ip} onInput={setIp} placeholder="192.168.1.20" hint="Optional. Rouse checks this address to see if the device is on." />
        <TextField label="Ports to check" value={ports} onInput={setPorts} placeholder="22, 80, 3389" hint="Optional. Leave empty to use common ports." />
      </>}
      <div class="row end"><Button disabled={bad} onClick={() => save({ macs, ...(d.wakeOnly && { wakeIp: ip.trim(), wakePorts: ports.split(/[,\s]+/).map(Number).filter((n) => n > 0 && n < 65536) }) })}>Save wake settings</Button></div>
    </section>
  );
}
