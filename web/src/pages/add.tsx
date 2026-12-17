// Add device wizard (03 §6.11).
import { useEffect, useState } from 'preact/hooks';
import { ArrowLeft, Laptop, Monitor, Terminal as TermIcon, Cpu, Smartphone, Power, Check, Download } from 'lucide-preact';
import { post, patch, base, token, parse, peerMode } from '../api/client';
import { on, devices } from '../api/live';
import type { Device, EnrollNew } from '../api/types';
import { Button, CodeBlock, QRCard, Stepper, TextField, Switch, Setting, Banner, Seg, Spinner } from '../ui/kit';
import { deviceIcons, iconLabels } from '../ui/icons';
import { go } from '../lib/router';
import { errorToast, toast } from '../lib/toast';
import { formatMAC, until } from '../lib/format';
import { useBusy, useTitle, useNow } from '../lib/hooks';

type Plat = 'windows' | 'darwin' | 'linux' | 'pi' | 'android' | 'wake';
const plats: { k: Plat; l: string; d: string; i: any }[] = [
  { k: 'windows', l: 'Windows', d: 'Windows 10 or 11', i: Monitor },
  { k: 'darwin', l: 'Mac', d: 'macOS 12 or newer', i: Laptop },
  { k: 'linux', l: 'Linux', d: 'Ubuntu, Fedora, Arch…', i: TermIcon },
  { k: 'pi', l: 'Raspberry Pi', d: 'Raspberry Pi OS', i: Cpu },
  { k: 'android', l: 'Android', d: 'Phone or tablet', i: Smartphone },
  { k: 'wake', l: 'Wake only', d: 'Something without Rouse', i: Power },
];
const tips = ['The device appears here as soon as the install finishes.', 'Installing takes about a minute.', 'Your device needs Tailscale too, so it can reach the Hub from anywhere.', 'You can close this page. The code works for 15 minutes.'];
const RELEASES = 'https://github.com/Yozway/Rouse/releases/latest';

export function AddDevicePage() {
  useTitle('Add device');
  if (peerMode.value) return <PeerAdd />;
  return <HubAdd />;
}

const DL = 'https://github.com/Yozway/Rouse/releases/latest/download';
const peerCmds: Record<string, string> = {
  windows: `& ([scriptblock]::Create((irm ${DL}/install.ps1)))`,
  linux: `curl -fsSL ${DL}/install.sh | sudo sh`,
  darwin: `curl -fsSL ${DL}/install.sh | sudo sh`,
};

/** No Hub: install Rouse there, sign in to the same Tailscale account, done. */
function PeerAdd() {
  const [plat, setPlat] = useState<Plat | null>(null);
  const known = useState(() => new Set(Object.keys(devices.value)))[0];
  const fresh = Object.values(devices.value).find((d) => !known.has(d.id) && !d.wakeOnly);
  const os = plat === 'pi' ? 'linux' : plat;
  return (
    <div class="page" style={{ maxWidth: 760 }}>
      <div class="topbar">
        <Button variant="icon" aria-label="Back" onClick={() => (plat ? setPlat(null) : go('/'))}><ArrowLeft size={22} /></Button>
        <h1 class="t1">Add a device</h1>
      </div>
      {!plat && <>
        <p class="muted">There's no Hub to join: put Rouse on the device and sign it in to <b>your Tailscale account</b>. It shows up here by itself.</p>
        <div class="tiles mt4">
          {plats.map((p) => <button class="tile" onClick={() => setPlat(p.k)}><p.i size={28} /><span><span class="t3" style={{ display: 'block' }}>{p.l}</span><span class="caption">{p.d}</span></span></button>)}
        </div>
      </>}
      {plat === 'wake' && <WakeOnlyForm />}
      {plat && plat !== 'wake' && <div class="stack">
        <h2 class="t2">1. Install Tailscale and sign in</h2>
        <p class="muted">Use the same account as your other devices: <a href="https://tailscale.com/download" target="_blank" rel="noopener">tailscale.com/download</a>.</p>
        <h2 class="t2 mt4">2. Install Rouse</h2>
        {plat === 'android' ? <>
          <p>On the phone, download <a href={`${DL}/rouse-android.apk`}>rouse-android.apk</a>, open it and tap <b>Install</b>. Open Rouse and follow the checklist.</p>
          <QRCard data={`${DL}/rouse-android.apk`} />
          <p class="caption muted">Scan with the phone's camera to download.</p>
        </> : <>
          {plat === 'windows' && <p>Easiest: download <a href={`${DL}/Rouse-Setup.exe`}>Rouse-Setup.exe</a> on that PC and double-click it. Or paste this in PowerShell (as administrator):</p>}
          {plat === 'darwin' && <p>Open Terminal on the Mac and paste:</p>}
          {(plat === 'linux' || plat === 'pi') && <p>Open a terminal on the device (or SSH in) and paste:</p>}
          <CodeBlock text={peerCmds[os as string]} />
        </>}
        <h2 class="t2 mt4">3. That's it</h2>
        {fresh ? <Banner kind="info" title={`${fresh.name} is here`}
            action={<Button variant="primary" onClick={() => go('/d/' + fresh.id)}>Open it</Button>}>It's ready to use.</Banner>
          : <div class="row gap2 muted"><Spinner /> Waiting for it to appear. Rouse looks for your devices every 20 seconds.</div>}
      </div>}
    </div>
  );
}

function HubAdd() {
  const [step, setStep] = useState(0);
  const [plat, setPlat] = useState<Plat | null>(null);
  const [enr, setEnr] = useState<EnrollNew | null>(null);
  const [newId, setNewId] = useState('');
  const [busy, run] = useBusy();
  const newCode = (p: Plat) => run(async () => {
    try { setEnr(await post<EnrollNew>('/api/enroll/new', { platform: p === 'pi' ? 'linux' : p })); } catch (e) { errorToast(e); }
  });
  useEffect(() => on((t, x) => { if (t === 'enroll_completed' && enr && x.code === enr.code) { setNewId(x.id); setStep(3); } }), [enr]);
  const pick = (p: Plat) => { setPlat(p); setStep(1); if (p !== 'wake') newCode(p); };
  return (
    <div class="page" style={{ maxWidth: 760 }}>
      <div class="topbar">
        <Button variant="icon" aria-label="Back" onClick={() => (step === 0 || step === 3 ? go('/') : setStep(step === 2 ? 1 : 0))}><ArrowLeft size={22} /></Button>
        <h1 class="t1">Add a device</h1>
      </div>
      <div style={{ marginBottom: 24 }}><Stepper step={step} total={plat === 'wake' ? 2 : 4} /></div>
      {step === 0 && <>
        <h2 class="t2">What are you adding?</h2>
        <div class="tiles mt4">
          {plats.map((p) => <button class="tile" onClick={() => pick(p.k)}><p.i size={28} /><span><span class="t3" style={{ display: 'block' }}>{p.l}</span><span class="caption">{p.d}</span></span></button>)}
        </div>
      </>}
      {step === 1 && plat === 'wake' && <WakeOnlyForm />}
      {step === 1 && plat && plat !== 'wake' && (!enr ? <div class="card"><Spinner /></div> : plat === 'android' ? <AndroidStep enr={enr} renew={() => newCode(plat)} next={() => setStep(2)} /> : <InstallStep plat={plat} enr={enr} next={() => setStep(2)} />)}
      {step === 2 && enr && <Waiting enr={enr} renew={() => plat && newCode(plat)} busy={busy} />}
      {step === 3 && devices.value[newId] && <Connected d={devices.value[newId]} />}
      {step === 3 && !devices.value[newId] && <div class="card"><Spinner /></div>}
    </div>
  );
}

function InstallStep({ plat, enr, next }: { plat: Plat; enr: EnrollNew; next: () => void }) {
  const [os, setOs] = useState<'windows' | 'darwin' | 'linux'>(plat === 'pi' ? 'linux' : (plat as 'windows'));
  const instr: Record<string, string[]> = {
    windows: ['Open PowerShell as administrator (right-click Start → "Terminal (Admin)").', 'Paste this command.', 'Press Enter. Windows may ask for permission: click Yes.'],
    darwin: ['Open Terminal (press ⌘ Space and type Terminal).', 'Paste this command.', 'Press Enter and type your Mac password when asked.'],
    linux: ['Open a terminal on the device (or SSH into it).', 'Paste this command.', 'Press Enter and type your password when asked.'],
  };
  const easy = os === 'windows' && enr.setupFile;
  return (
    <div class="stack">
      <h2 class="t2">Install Rouse</h2>
      <Seg label="Operating system" value={os} onChange={setOs} options={[['windows', 'Windows'], ['linux', 'Linux'], ['darwin', 'Mac']]} />
      {easy && <SetupFileCard />}
      {easy && <p class="caption">Or, if you're at that PC and prefer a command:</p>}
      <ol class="col gap2" style={{ paddingLeft: 20, margin: 0 }}>{instr[os].map((s) => <li>{s}</li>)}</ol>
      <CodeBlock text={enr.commands[os]} />
      <details class="card" style={{ padding: '4px 16px' }}>
        <summary>Prefer a download?</summary>
        <div class="stack" style={{ paddingBottom: 16 }}>
          <p class="muted">Download Rouse, run it, and enter this code when it asks:</p>
          <div class="bigcode">{enr.code}</div>
          <p class="caption">Hub address: <span class="mono">{enr.hub}</span></p>
          <Button href={RELEASES} target="_blank" rel="noreferrer"><Download size={18} />Download Rouse</Button>
          <p class="caption">Or, if Rouse is already installed: <span class="mono">{enr.commands.manual}</span></p>
        </div>
      </details>
      <Banner title="Builds aren't signed yet">Windows SmartScreen or macOS Gatekeeper may warn you. On Windows click "More info → Run anyway"; on Mac, right-click the app and choose Open.</Banner>
      <div class="row end"><Button variant="primary" size="l" onClick={next}>I ran it</Button></div>
    </div>
  );
}

// Double-click installer: the Hub's own Windows program with this Hub and a 24-hour
// one-time code built in. Made for sending to someone who shouldn't need PowerShell.
function SetupFileCard() {
  const [busy, run] = useBusy();
  const [done, setDone] = useState(false);
  const download = () => run(async () => {
    try {
      const res = await fetch(base + '/api/enroll/setup-file', { method: 'POST', headers: { Authorization: 'Bearer ' + token.value } });
      if (!res.ok) { await parse(res); return; }
      const url = URL.createObjectURL(await res.blob());
      const a = document.createElement('a');
      a.href = url; a.download = 'Rouse-Setup.exe';
      document.body.appendChild(a); a.click(); a.remove();
      setTimeout(() => URL.revokeObjectURL(url), 60_000);
      setDone(true);
      toast('Setup file downloaded');
    } catch (e) { errorToast(e); }
  });
  return (
    <div class="card stack">
      <h3 class="t3">Easiest: a setup file</h3>
      <ol class="col gap2" style={{ paddingLeft: 20, margin: 0 }}>
        <li>Download <b>Rouse-Setup.exe</b> and copy or send it to the PC you're adding.</li>
        <li>On that PC: make sure Tailscale is on, then double-click the file.</li>
        <li>Click <b>Yes</b> when Windows asks. It installs and connects by itself.</li>
      </ol>
      <div class="row"><Button variant="primary" onClick={download} disabled={busy}><Download size={18} />{done ? 'Download another' : 'Download setup file'}</Button></div>
      <p class="caption">Each file works once, for 24 hours. If Windows says "Windows protected your PC", click <b>More info → Run anyway</b> (Rouse isn't code-signed).</p>
    </div>
  );
}

function AndroidStep({ enr, renew, next }: { enr: EnrollNew; renew: () => void; next: () => void }) {
  return (
    <div class="stack">
      <h2 class="t2">Scan with the phone you want to add</h2>
      <p class="muted">Open the Rouse app on that phone, choose "Control this phone from my Hub", and scan this code.</p>
      <div class="row" style={{ justifyContent: 'center' }}><QRCard data={enr.deepLink} code={enr.code} expiresAt={enr.expiresAt} onRenew={renew} /></div>
      <details class="card" style={{ padding: '4px 16px' }}>
        <summary>Don't have Rouse on it yet?</summary>
        <div class="stack" style={{ paddingBottom: 16 }}>
          <p class="muted">Scan this with the phone to download the app, install it, then come back here.</p>
          <div class="row" style={{ justifyContent: 'center' }}><QRCard data={RELEASES} /></div>
        </div>
      </details>
      <div class="row end"><Button variant="primary" size="l" onClick={next}>I scanned it</Button></div>
    </div>
  );
}

function Waiting({ enr, renew, busy }: { enr: EnrollNew; renew: () => void; busy: boolean }) {
  const now = useNow(1000);
  const expired = now > enr.expiresAt;
  return (
    <div class="card center" aria-live="polite">
      {expired ? <>
        <h2 class="t2">That code expired</h2>
        <p class="muted mt2">Codes last 15 minutes for safety.</p>
        <Button variant="primary" class="mt4" loading={busy} onClick={renew}>Get a new code</Button>
      </> : <>
        <div class="radar" aria-hidden="true"><i /><i /><i /><b /></div>
        <h2 class="t2">Waiting for your device to connect…</h2>
        <p class="caption num mt2">Code {enr.code} · expires in {until(enr.expiresAt, now)}</p>
        <p class="muted mt4">{tips[Math.floor(now / 6000) % tips.length]}</p>
      </>}
    </div>
  );
}

function Connected({ d }: { d: Device }) {
  const [name, setName] = useState(d.name);
  const [icon, setIcon] = useState(d.icon || 'monitor');
  const [ask, setAsk] = useState(d.askConsent);
  const [busy, run] = useBusy();
  const done = () => run(async () => {
    try { await patch(`/api/devices/${d.id}`, { name: name.trim() || d.name, icon, askConsent: ask }); go('/d/' + d.id); }
    catch (e) { errorToast(e); }
  });
  return (
    <div class="stack">
      <div class="center"><div class="success-check"><Check size={36} /></div><h2 class="t1 mt4">{d.name} is connected</h2></div>
      <div class="card stack">
        <TextField label="Name" value={name} onInput={setName} maxLength={60} />
        <div class="field"><span class="label">Icon</span>
          <div class="row wrap gap2">{Object.entries(deviceIcons).map(([k, I]) => <button type="button" class="chip" aria-pressed={icon === k} aria-label={iconLabels[k]} title={iconLabels[k]} style={{ width: 48, height: 48, justifyContent: 'center', padding: 0 }} onClick={() => setIcon(k)}><I size={20} /></button>)}</div>
        </div>
        <Setting title="Ask before remote control" desc="Someone at the device must accept each session."><Switch label="Ask before remote control" checked={ask} onChange={setAsk} /></Setting>
        {d.capabilities?.wake && <p class="caption">This device can also wake other devices on its network.</p>}
      </div>
      <div class="row end"><Button variant="primary" size="l" loading={busy} onClick={done}>Done</Button></div>
    </div>
  );
}

function WakeOnlyForm() {
  const [name, setName] = useState('');
  const [mac, setMac] = useState('');
  const [ip, setIp] = useState('');
  const [icon, setIcon] = useState('monitor');
  const [busy, run] = useBusy();
  const valid = /^([0-9A-F]{2}:){5}[0-9A-F]{2}$/.test(mac);
  const save = () => run(async () => {
    try { const d = await post<Device>('/api/devices/wake-only', { name: name.trim(), mac, ip: ip.trim(), icon }); toast(`${name} added`); go('/d/' + d.id); }
    catch (e) { errorToast(e); }
  });
  return (
    <form class="stack" onSubmit={(e) => { e.preventDefault(); if (valid && name.trim()) save(); }}>
      <h2 class="t2">Add a wake-only device</h2>
      <p class="muted">For devices you only want to switch on, like a NAS or a PC without Rouse. A Rouse device on the same network sends the wake-up signal.</p>
      <div class="card stack">
        <TextField label="Name" value={name} onInput={setName} placeholder="Living-room NAS" maxLength={60} />
        <TextField label="Network card address (MAC)" mono value={mac} onInput={(v) => setMac(formatMAC(v))} placeholder="AA:BB:CC:DD:EE:FF" error={mac.length >= 17 && !valid ? 'Six pairs, like AA:BB:CC:DD:EE:FF.' : null} />
        <details><summary>How do I find this?</summary>
          <ul class="muted" style={{ marginTop: 0, lineHeight: '24px' }}>
            <li><b>Windows:</b> run <span class="mono">getmac /v</span> and use the "Physical Address" of the Ethernet adapter.</li>
            <li><b>Linux:</b> run <span class="mono">ip link</span> and use the "link/ether" value of the wired interface.</li>
            <li><b>Mac:</b> System Settings → Network → Ethernet → Details → Hardware.</li>
            <li><b>NAS or router:</b> look in its network settings, or in your router's list of connected devices.</li>
          </ul>
        </details>
        <TextField label="IP address (optional)" value={ip} onInput={setIp} placeholder="192.168.1.20" hint="Lets Rouse show whether it's on." />
        <div class="field"><span class="label">Icon</span>
          <div class="row wrap gap2">{Object.entries(deviceIcons).map(([k, I]) => <button type="button" class="chip" aria-pressed={icon === k} aria-label={iconLabels[k]} title={iconLabels[k]} style={{ width: 48, height: 48, justifyContent: 'center', padding: 0 }} onClick={() => setIcon(k)}><I size={20} /></button>)}</div>
        </div>
      </div>
      <div class="row end"><Button variant="primary" size="l" type="submit" loading={busy} disabled={!valid || !name.trim()}>Add device</Button></div>
    </form>
  );
}
