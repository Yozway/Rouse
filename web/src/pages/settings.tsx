// Settings (03 §6.14): account, browsers, users, groups, Hub, about.
import { useEffect, useState } from 'preact/hooks';
import { User as UserIcon, Monitor, Users, FolderKey, Server, Info, LogOut, Trash, Plus, Link as LinkIcon, ChevronRight, ArrowLeft, ExternalLink } from 'lucide-preact';
import { post, patch, del, get, setToken, peerMode } from '../api/client';
import { me, stopLive, deviceList } from '../api/live';
import type { Group, Session, User, Settings, Role, Info as HubInfo, UpdateInfo } from '../api/types';
import { R, RightNames } from '../api/types';
import { Button, Switch, Setting, Sheet, TextField, Skeleton, ErrorState, Seg, Field, CodeBlock, Banner } from '../ui/kit';
import { href, go } from '../lib/router';
import { useLoad, useBusy, useTitle } from '../lib/hooks';
import { toast, errorToast } from '../lib/toast';
import { theme, unitF, type Theme } from '../lib/theme';
import { ago, abs, updateNote } from '../lib/format';

const sections = [
  { k: 'account', l: 'Your account', i: UserIcon, admin: false },
  { k: 'browsers', l: 'Signed-in browsers', i: Monitor, admin: false },
  { k: 'users', l: 'People', i: Users, admin: true },
  { k: 'groups', l: 'Device groups', i: FolderKey, admin: true },
  { k: 'hub', l: 'Hub', i: Server, admin: true }, // shown as "This device" with no Hub
  { k: 'about', l: 'About', i: Info, admin: false },
];

export function SettingsPage({ section }: { section: string }) {
  useTitle('Settings');
  const admin = me.value?.role === 'owner' || me.value?.role === 'admin';
  const peer = peerMode.value;
  const list = sections.filter((s) => admin || !s.admin).map((s) => peer && s.k === 'hub' ? { ...s, l: 'This device' } : s);
  const wide = typeof innerWidth !== 'undefined' && innerWidth >= 768;
  const cur = section || (wide ? 'account' : '');
  const nav = (
    <nav class="card flush list" aria-label="Settings sections">
      {list.map((s) => <a class="item" href={href('/settings/' + s.k)} aria-current={cur === s.k ? 'page' : undefined} style={cur === s.k ? { background: 'var(--surface-2)' } : undefined}><s.i size={20} class="faint" /><span class="grow">{s.l}</span><ChevronRight size={18} class="faint" /></a>)}
      {!peer && <button class="item" onClick={signOut}><LogOut size={20} class="faint" /><span class="grow">Sign out</span></button>}
    </nav>
  );
  return (
    <div class="page" style={{ maxWidth: 1080 }}>
      <div class="topbar">
        {!wide && cur && <Button variant="icon" aria-label="Back to settings" onClick={() => go('/settings')}><ArrowLeft size={22} /></Button>}
        <h1 class="t1">{!wide && cur ? list.find((s) => s.k === cur)?.l : 'Settings'}</h1>
      </div>
      {!wide && !cur ? nav : (
        <div style={{ display: 'grid', gridTemplateColumns: wide ? '260px 1fr' : '1fr', gap: 24, alignItems: 'start' }}>
          {wide && nav}
          <div class="stack-lg" style={{ minWidth: 0 }}>
            {cur === 'account' && <Account />}
            {cur === 'browsers' && <Browsers />}
            {cur === 'users' && admin && <People />}
            {cur === 'groups' && admin && <Groups />}
            {cur === 'hub' && admin && <Hub />}
            {cur === 'about' && <About />}
          </div>
        </div>
      )}
    </div>
  );
}

async function signOut() {
  try { await post('/api/logout'); } catch { /* already gone */ }
  stopLive(); setToken(''); go('/login', true);
}

function Account() {
  const u = me.value!;
  const [display, setDisplay] = useState(u.display);
  const [cur, setCur] = useState('');
  const [pw, setPw] = useState('');
  const [pin, setPin] = useState('');
  const [busy, run] = useBusy();
  const save = (body: Record<string, unknown>, msg: string, after?: () => void) => run(async () => { try { await patch('/api/me', body); toast(msg); after?.(); } catch (e) { errorToast(e); } });
  return <>
    <section class="card stack">
      <h2 class="t3">Profile</h2>
      <p class="caption">Signed in as <b>{u.username}</b> · {roleName(u.role)}</p>
      <form class="row top" onSubmit={(e) => { e.preventDefault(); save({ display }, 'Name saved'); }}>
        <div class="grow"><TextField label="Display name" value={display} onInput={setDisplay} hint="Shown in activity and on devices when you connect." /></div>
        <Button type="submit" style={{ marginTop: 25 }} disabled={!display.trim() || display === u.display}>Save</Button>
      </form>
    </section>
    <section class="card stack">
      <h2 class="t3">Appearance</h2>
      <Setting title="Theme"><Seg<Theme> label="Theme" value={theme.value} onChange={(v) => { theme.value = v; }} options={[['system', 'Auto'], ['dark', 'Dark'], ['light', 'Light']]} /></Setting>
      <Setting title="Temperature"><Seg label="Temperature unit" value={unitF.value ? 'F' : 'C'} onChange={(v) => { unitF.value = v === 'F'; }} options={[['C', '°C'], ['F', '°F']]} /></Setting>
    </section>
    {peerMode.value ? <section class="card stack">
      <h2 class="t3">Sign-in</h2>
      <p class="caption">You sign in with your Tailscale account, so there's no Rouse password. Anyone who isn't signed in to your Tailscale can't open Rouse at all.</p>
    </section> : <section class="card stack">
      <h2 class="t3">Password</h2>
      <form class="stack" onSubmit={(e) => { e.preventDefault(); save({ currentPassword: cur, newPassword: pw }, 'Password changed. Other browsers were signed out.', () => { setCur(''); setPw(''); }); }}>
        <TextField label="Current password" type="password" value={cur} onInput={setCur} autoComplete="current-password" />
        <TextField label="New password" type="password" value={pw} onInput={setPw} autoComplete="new-password" hint="At least 8 characters." />
        <div class="row end"><Button type="submit" loading={busy} disabled={!cur || pw.length < 8}>Change password</Button></div>
      </form>
    </section>}
    <section class="card stack">
      <h2 class="t3">PIN</h2>
      <p class="caption">{u.hasPin ? 'Your PIN is set.' : 'No PIN yet.'} Rouse can ask for it before remote control, terminal, files or power actions, so a borrowed phone can't do much.</p>
      <form class="row top" onSubmit={(e) => { e.preventDefault(); save({ pin }, pin ? 'PIN saved' : 'PIN removed', () => setPin('')); }}>
        <div class="grow"><TextField label={u.hasPin ? 'New PIN' : 'PIN'} type="password" inputMode="numeric" mono value={pin} onInput={(v) => setPin(v.replace(/\D/g, '').slice(0, 12))} hint="4 to 12 digits." autoComplete="off" /></div>
        <Button type="submit" style={{ marginTop: 25 }} disabled={pin.length < 4}>Save PIN</Button>
      </form>
    </section>
  </>;
}

function Browsers() {
  const s = useLoad<{ sessions: Session[]; current: string }>('/api/sessions');
  const [busy, run] = useBusy();
  if (s.error) return <ErrorState error={s.error} onRetry={s.reload} />;
  if (!s.data) return <Skeleton h={200} />;
  const revoke = (x: Session) => run(async () => { try { await del(`/api/sessions/${x.id}`); toast(`${x.name || 'Browser'} signed out`); s.reload(); } catch (e) { errorToast(e); } });
  const admin = me.value?.role === 'owner' || me.value?.role === 'admin';
  return (
    <section class="card flush">
      <div style={{ padding: 16 }}><h2 class="t3">Signed-in browsers</h2><p class="caption">Sign out any browser you don't recognise. {admin ? 'You see everyone\'s, because you manage this Rouse.' : ''}</p></div>
      <div class="list">{s.data.sessions.map((x) => (
        <div class="item">
          <Monitor size={20} class="faint" />
          <div class="grow"><div class="strong">{x.name || 'Browser'}{x.id === s.data!.current && <span class="badge ok" style={{ marginLeft: 8 }}>This browser</span>}</div>
            <div class="caption">{admin && x.userName ? `${x.userName} · ` : ''}{x.ip} · active {ago(x.lastSeen)} · signed in {abs(x.createdAt)}</div></div>
          {x.id !== s.data!.current && <Button size="s" variant="danger" loading={busy} onClick={() => revoke(x)}>Sign out</Button>}
        </div>
      ))}</div>
    </section>
  );
}

const roleName = (r: Role) => ({ owner: 'Owner', admin: 'Admin', operator: 'Operator', viewer: 'Viewer' })[r];
const roleDesc: Record<string, string> = {
  admin: 'Everything, including people and settings.',
  operator: 'Wake, control and manage devices in their groups. No settings.',
  viewer: 'Can only see devices and their status.',
};
const inviteLink = (code: string) => `${location.origin}${location.pathname}#/invite/${code}`;

function People() {
  const users = useLoad<User[]>('/api/users');
  const groups = useLoad<Group[]>('/api/groups');
  const [add, setAdd] = useState(false);
  const [invite, setInvite] = useState<{ name: string; code: string } | null>(null);
  const [edit, setEdit] = useState<User | null>(null);
  if (users.error) return <ErrorState error={users.error} onRetry={users.reload} />;
  return <>
    <section class="card flush">
      <div class="row between" style={{ padding: 16 }}><div><h2 class="t3">People</h2><p class="caption">{peerMode.value ? 'Each person signs in with their own Tailscale account. Share your devices with them in Tailscale first, then add them here.' : 'Each person signs in with their own username and password.'}</p></div><Button variant="primary" onClick={() => setAdd(true)}><Plus size={18} />Add person</Button></div>
      {!users.data ? <div style={{ padding: 16 }}><Skeleton h={120} /></div> : <div class="list">{users.data.map((u) => (
        <button class="item" onClick={() => u.role !== 'owner' && u.id !== me.value?.id && setEdit(u)} disabled={u.role === 'owner' || u.id === me.value?.id}>
          <UserIcon size={20} class="faint" />
          <div class="grow"><div class="strong">{u.display || u.username} <span class="caption">@{u.username}</span></div>
            <div class="caption">{roleName(u.role)}{u.disabled ? ' · disabled' : ''}{u.lastLogin ? ` · last signed in ${ago(u.lastLogin)}` : ' · hasn\'t signed in yet'}</div></div>
          {u.role !== 'owner' && u.id !== me.value?.id && <ChevronRight size={18} class="faint" />}
        </button>
      ))}</div>}
    </section>
    {add && <AddPerson groups={groups.data ?? []} close={() => setAdd(false)} done={(name, code) => { setAdd(false); users.reload(); if (code) setInvite({ name, code }); else toast(`${name} can now open Rouse`); }} />}
    {invite && <Sheet title={`Send this link to ${invite.name}`} desc="It works once and expires in 7 days. They'll choose their own password." onClose={() => setInvite(null)} footer={<Button variant="primary" onClick={() => setInvite(null)}>Done</Button>}>
      <CodeBlock text={inviteLink(invite.code)} />
      <p class="caption mt2">They also need Tailscale on their device and access to your tailnet, so they can reach the Hub.</p>
    </Sheet>}
    {edit && <EditPerson u={edit} groups={groups.data ?? []} close={() => setEdit(null)} done={() => { setEdit(null); users.reload(); }} reinvited={(code) => { setInvite({ name: edit.display || edit.username, code }); setEdit(null); }} />}
  </>;
}

function AddPerson({ groups, close, done }: { groups: Group[]; close: () => void; done: (name: string, code: string) => void }) {
  const [username, setUsername] = useState('');
  const [display, setDisplay] = useState('');
  const [role, setRole] = useState<Role>('operator');
  const [gs, setGs] = useState<Record<string, number>>(Object.fromEntries(groups.slice(0, 1).map((g) => [g.id, R.All & ~R.Manage])));
  const [busy, run] = useBusy();
  const peer = peerMode.value;
  const save = () => run(async () => {
    try { const r = await post<{ user: User; invite?: string }>('/api/users', { username: username.trim(), display: display.trim() || (peer ? '' : username.trim()), role, groups: role === 'admin' ? {} : gs }); done(r.user.display || r.user.username, r.invite ?? ''); }
    catch (e) { errorToast(e); }
  });
  return (
    <Sheet title="Add a person" wide onClose={close} footer={<><Button onClick={close}>Cancel</Button><Button variant="primary" loading={busy} disabled={username.trim().length < 2} onClick={save}>{peer ? <><Plus size={18} />Add</> : <><LinkIcon size={18} />Create invite link</>}</Button></>}>
      <div class="stack">
        {peer ? <TextField label="Tailscale login" type="email" value={username} onInput={setUsername} autoCapitalize="none" placeholder="alex@gmail.com" hint="The account they use for Tailscale. Find it in the Tailscale admin console under Users." />
          : <TextField label="Username" value={username} onInput={setUsername} autoCapitalize="none" hint="What they type to sign in." />}
        <TextField label="Display name" value={display} onInput={setDisplay} placeholder={username} />
        <RolePicker role={role} onChange={setRole} />
        {role !== 'admin' && <GroupRights groups={groups} value={gs} onChange={setGs} />}
      </div>
    </Sheet>
  );
}

function RolePicker({ role, onChange }: { role: Role; onChange: (r: Role) => void }) {
  const owner = me.value?.role === 'owner';
  return (
    <div class="field"><span class="label">Role</span>
      {(['admin', 'operator', 'viewer'] as Role[]).filter((r) => owner || r !== 'admin').map((r) => <label class="check"><input type="radio" name="role" checked={role === r} onChange={() => onChange(r)} /><span><span class="strong">{roleName(r)}</span><br /><span class="caption">{roleDesc[r]}</span></span></label>)}
    </div>
  );
}

/** GroupRights: per-group rights (MeshCentral-style). 0 removes access. */
function GroupRights({ groups, value, onChange }: { groups: Group[]; value: Record<string, number>; onChange: (v: Record<string, number>) => void }) {
  return (
    <div class="field"><span class="label">Device groups and rights</span>
      {groups.map((g) => { const r = value[g.id] ?? 0; return (
        <details class="card" style={{ padding: '4px 16px' }} open={r > 0}>
          <summary><span class="grow">{g.name}</span><span class="caption">{r === 0 ? 'No access' : r === R.All ? 'Everything' : `${RightNames.filter(([b]) => r & b).length} rights`}</span></summary>
          <div class="rights" style={{ paddingBottom: 12 }}>
            {RightNames.map(([bit, label]) => <label class="check"><input type="checkbox" checked={!!(r & bit)} onChange={(e) => { let n = (e.target as HTMLInputElement).checked ? r | bit : r & ~bit; if (n && !(n & R.View)) n |= R.View; if (bit === R.View && !(n & R.View)) n = 0; onChange({ ...value, [g.id]: n }); }} />{label}</label>)}
          </div>
        </details>
      ); })}
      <span class="hint">"Manage" lets them rename, move, disconnect and remove devices in that group.</span>
    </div>
  );
}

function EditPerson({ u, groups, close, done, reinvited }: { u: User; groups: Group[]; close: () => void; done: () => void; reinvited: (code: string) => void }) {
  const [role, setRole] = useState<Role>(u.role);
  const [gs, setGs] = useState<Record<string, number>>(() => Object.fromEntries(groups.map((g) => [g.id, g.members?.find((m) => m.userId === u.id)?.rights ?? 0])));
  const [disabled, setDisabled] = useState(u.disabled);
  const [confirm, setConfirm] = useState(false);
  const [busy, run] = useBusy();
  const save = () => run(async () => { try { await patch(`/api/users/${u.id}`, { role, disabled, groups: gs }); toast('Saved'); done(); } catch (e) { errorToast(e); } });
  const remove = () => run(async () => { try { await del(`/api/users/${u.id}`); toast(`${u.username} removed`); done(); } catch (e) { errorToast(e); } });
  const reinvite = () => run(async () => { try { const r = await post<{ invite: string }>(`/api/users/${u.id}/invite`); reinvited(r.invite); } catch (e) { errorToast(e); } });
  if (confirm) return <Sheet title={`Remove ${u.display || u.username}?`} desc="They're signed out everywhere and can't sign in again. Their activity history stays." onClose={() => setConfirm(false)} footer={<><Button onClick={() => setConfirm(false)}>Cancel</Button><Button variant="danger" loading={busy} onClick={remove}>Remove {u.username}</Button></>} />;
  return (
    <Sheet title={u.display || u.username} desc={`@${u.username}`} wide onClose={close}
      footer={<><Button variant="danger" onClick={() => setConfirm(true)}><Trash size={18} />Remove</Button>{!peerMode.value && <Button onClick={reinvite}><LinkIcon size={18} />New password link</Button>}<Button variant="primary" loading={busy} onClick={save}>Save</Button></>}>
      <div class="stack">
        <RolePicker role={role} onChange={setRole} />
        {role !== 'admin' && <GroupRights groups={groups} value={gs} onChange={setGs} />}
        <Setting title="Disable this account" desc="Signs them out everywhere until you turn it back on."><Switch label="Disable account" checked={disabled} onChange={setDisabled} /></Setting>
      </div>
    </Sheet>
  );
}

function Groups() {
  const groups = useLoad<Group[]>('/api/groups');
  const users = useLoad<User[]>('/api/users');
  const [edit, setEdit] = useState<Group | null>(null);
  if (groups.error) return <ErrorState error={groups.error} onRetry={groups.reload} />;
  return <>
    <section class="card flush">
      <div class="row between" style={{ padding: 16 }}><div><h2 class="t3">Device groups</h2><p class="caption">Groups decide who can see and do what. Every device belongs to one group.</p></div>
        <Button variant="primary" onClick={() => setEdit({ id: '', name: '', description: '', createdAt: 0, members: [] })}><Plus size={18} />New group</Button></div>
      {!groups.data ? <div style={{ padding: 16 }}><Skeleton h={100} /></div> : <div class="list">{groups.data.map((g) => {
        const n = deviceList.value.filter((d) => d.groupId === g.id).length;
        return <button class="item" onClick={() => setEdit(g)}><FolderKey size={20} class="faint" /><div class="grow"><div class="strong">{g.name}</div><div class="caption">{n} {n === 1 ? 'device' : 'devices'} · {g.members?.length ?? 0} {g.members?.length === 1 ? 'person' : 'people'}{g.description ? ` · ${g.description}` : ''}</div></div><ChevronRight size={18} class="faint" /></button>;
      })}</div>}
    </section>
    {edit && <GroupSheet g={edit} users={(users.data ?? []).filter((u) => u.role !== 'owner' && u.role !== 'admin')} close={() => setEdit(null)} done={() => { setEdit(null); groups.reload(); }} />}
  </>;
}

function GroupSheet({ g, users, close, done }: { g: Group; users: User[]; close: () => void; done: () => void }) {
  const [name, setName] = useState(g.name);
  const [desc, setDesc] = useState(g.description);
  const [members, setMembers] = useState<Record<string, number>>(() => Object.fromEntries(users.map((u) => [u.id, g.members?.find((m) => m.userId === u.id)?.rights ?? 0])));
  const [busy, run] = useBusy();
  const save = () => run(async () => {
    try {
      if (g.id) await patch(`/api/groups/${g.id}`, { name, description: desc, members });
      else { const n = await post<Group>('/api/groups', { name, description: desc }); await patch(`/api/groups/${n.id}`, { members }); }
      toast('Group saved'); done();
    } catch (e) { errorToast(e); }
  });
  const remove = () => run(async () => { try { await del(`/api/groups/${g.id}`); toast('Group deleted'); done(); } catch (e) { errorToast(e); } });
  return (
    <Sheet title={g.id ? g.name : 'New group'} wide onClose={close}
      footer={<>{g.id && <Button variant="danger" onClick={remove}><Trash size={18} />Delete</Button>}<Button onClick={close}>Cancel</Button><Button variant="primary" loading={busy} disabled={!name.trim()} onClick={save}>Save</Button></>}>
      <div class="stack">
        <TextField label="Name" value={name} onInput={setName} placeholder="Office" />
        <TextField label="Description" value={desc} onInput={setDesc} placeholder="Optional" />
        <div class="field"><span class="label">People and their rights</span>
          {users.length === 0 && <span class="hint">Owners and admins can always do everything. Add operators or viewers in People to give them access here.</span>}
          {users.map((u) => { const r = members[u.id] ?? 0; return (
            <details class="card" style={{ padding: '4px 16px' }} open={r > 0}>
              <summary><span class="grow">{u.display || u.username} <span class="caption">({roleName(u.role)})</span></span><span class="caption">{r === 0 ? 'No access' : `${RightNames.filter(([b]) => r & b).length} rights`}</span></summary>
              <div class="rights" style={{ paddingBottom: 12 }}>{RightNames.map(([bit, label]) => <label class="check"><input type="checkbox" checked={!!(r & bit)} onChange={(e) => { let n = (e.target as HTMLInputElement).checked ? r | bit : r & ~bit; if (n && !(n & R.View)) n |= R.View; if (bit === R.View && !(n & R.View)) n = 0; setMembers({ ...members, [u.id]: n }); }} />{label}</label>)}</div>
            </details>
          ); })}
        </div>
        {g.id && <p class="caption">Deleting a group moves its devices to the default group.</p>}
      </div>
    </Sheet>
  );
}

function Hub() {
  const s = useLoad<Settings>('/api/settings');
  const info = useLoad<HubInfo>('/api/info');
  const upd0 = useLoad<UpdateInfo>('/api/update');
  const [updNow, setUpdNow] = useState<UpdateInfo | null>(null);
  const upd = { data: updNow ?? upd0.data };
  const [checking, setChecking] = useState(false);
  const checkNow = async () => { setChecking(true); try { setUpdNow(await get<UpdateInfo>('/api/update?refresh=1')); } catch (e) { errorToast(e); } finally { setChecking(false); } };
  const [v, setV] = useState<Settings | null>(null);
  const [busy, run] = useBusy();
  useEffect(() => { if (s.data) setV(s.data); }, [s.data]);
  if (s.error) return <ErrorState error={s.error} onRetry={s.reload} />;
  if (!v) return <Skeleton h={300} />;
  const save = (p: Partial<Settings>) => run(async () => { try { const n = await patch<Settings>('/api/settings', p); setV(n); toast('Saved'); } catch (e) { errorToast(e); } });
  const pinFor = v.pinFor ?? [];
  const togglePin = (k: string, on: boolean) => save({ pinFor: on ? [...pinFor, k] : pinFor.filter((x) => x !== k) });
  const peer = peerMode.value;
  return <>
    <section class="card stack">
      <h2 class="t3">{peer ? 'This device' : 'Hub'}</h2>
      {peer && <p class="caption">There's no Hub: every device runs Rouse and you can open the dashboard on any of them. These settings apply to the Rouse on this device.</p>}
      <form class="row top" onSubmit={(e) => { e.preventDefault(); save({ name: v.name }); }}>
        <div class="grow"><TextField label={peer ? 'Name' : 'Hub name'} value={v.name} onInput={(name) => setV({ ...v, name })} /></div>
        <Button type="submit" style={{ marginTop: 25 }}>Save</Button>
      </form>
      <form class="row top" onSubmit={(e) => { e.preventDefault(); save({ publicUrl: v.publicUrl }); }}>
        <div class="grow"><TextField label="Dashboard address" value={v.publicUrl} onInput={(publicUrl) => setV({ ...v, publicUrl })} placeholder="http://old-phone:8765" hint="Used in alert links and install commands. Leave empty to use the Tailscale name." /></div>
        <Button type="submit" style={{ marginTop: 25 }}>Save</Button>
      </form>
      <table class="kv"><tbody>
        <tr><td>Version</td><td>{info.data?.version ?? '…'}{upd.data?.latest && upd.data.latest !== upd.data.current.replace(/^v/, '')
          ? <span class="badge warn" style={{ marginLeft: 8 }}>{upd.data.latest} available</span>
          : <span class="caption" style={{ marginLeft: 8 }}>{updateNote(upd.data)}</span>}
          {upd.data?.enabled && <Button size="s" variant="ghost" loading={checking} onClick={checkNow} style={{ marginLeft: 8 }}>Check now</Button>}</td></tr>
        <tr><td>Connection</td><td>{info.data?.https ? 'HTTPS' : 'HTTP over Tailscale (encrypted by Tailscale)'}</td></tr>
      </tbody></table>
      {upd.data?.latest && upd.data.latest !== upd.data.current.replace(/^v/, '') && <Banner title="An update is available">{peer ? <>Open each computer in Devices → Settings → <b>Update</b>, or install the new app on your phones.</> : <>Open the Hub in Devices → Settings → <b>Update</b>, or install the new app on the Hub phone. Other devices update from their own Settings tab.</>}</Banner>}
    </section>
    <section class="card">
      <h2 class="t3">Security</h2>
      <p class="caption">Ask for the person's PIN before these actions. People without a PIN are asked to set one first.</p>
      {[['desktop', 'Remote control'], ['terminal', 'Terminal'], ['files', 'Files'], ['power', 'Power actions and scripts']].map(([k, l]) => <Setting title={l}><Switch label={`PIN for ${l}`} checked={pinFor.includes(k)} onChange={(on) => togglePin(k, on)} /></Setting>)}
      <Field label="Stay signed in for">{(id) => <select id={id} class="input" value={v.sessionDays} onChange={(e) => save({ sessionDays: Number((e.target as HTMLSelectElement).value) })}>{[1, 7, 30, 90, 365].map((n) => <option value={n}>{n === 1 ? '1 day' : `${n} days`} without use</option>)}</select>}</Field>
    </section>
    <section class="card">
      <h2 class="t3">Data</h2>
      <Field label="Keep charts for" hint="Older detailed data is removed to keep Rouse light.">{(id) => <select id={id} class="input" value={v.retentionDays} onChange={(e) => save({ retentionDays: Number((e.target as HTMLSelectElement).value) })}>{[7, 14, 30, 90].map((n) => <option value={n}>{n} days</option>)}</select>}</Field>
      <Setting title="Check for updates" desc="Asks GitHub once every 6 hours for the latest version number. Nothing else is sent."><Switch label="Check for updates" checked={v.updateCheck} onChange={(updateCheck) => save({ updateCheck })} /></Setting>
      <div class="row mt2"><Button href={href('/activity')}>Export activity (CSV)</Button></div>
    </section>
    <span class="sr">{busy ? 'Saving' : ''}</span>
  </>;
}

function About() {
  const info = useLoad<HubInfo>('/api/info');
  return (
    <section class="card stack">
      <div class="row"><img src="/icon.svg" width={48} height={48} alt="" /><div><h2 class="t2">Rouse</h2><p class="caption">Wake, watch, and take control.</p></div></div>
      <table class="kv"><tbody>
        <tr><td>Version</td><td>{info.data?.version ?? '…'}</td></tr>
        <tr><td>Licence</td><td>MIT. Third-party parts use MIT, BSD or Apache-2.0 licences.</td></tr>
      </tbody></table>
      <div class="row wrap gap2">
        <Button href="https://github.com/Yozway/Rouse" target="_blank" rel="noreferrer"><ExternalLink size={18} />GitHub</Button>
        <Button href="https://github.com/Yozway/Rouse/tree/main/docs/guides" target="_blank" rel="noreferrer">Guides</Button>
        <Button href="https://github.com/Yozway/Rouse/blob/main/docs/guides/10-troubleshooting.md" target="_blank" rel="noreferrer">Troubleshooting</Button>
      </div>
    </section>
  );
}
