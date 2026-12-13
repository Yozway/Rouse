// Dev gallery: every component in every state (03 §5). Reached at #/dev/gallery.
import { useState } from 'preact/hooks';
import { Power, Plus } from 'lucide-preact';
import type { Device } from '../api/types';
import { R } from '../api/types';
import { Button, StatusPill, MiniMeter, RingGauge, Switch, Setting, Seg, Sheet, CodeBlock, EmptyState, Skeleton, CardSkeleton, Banner, Stepper, TextField, ErrorState } from '../ui/kit';
import { Chart } from '../ui/chart';
import { DeviceCard } from './devices';
import { toast } from '../lib/toast';
import { ApiError } from '../api/client';

const base: Device = {
  id: 'g1', groupId: '', name: 'Gaming PC', icon: 'gamepad-2', hostname: 'gaming-pc', platform: 'windows', os: 'Windows 11 Pro', arch: 'amd64', version: '1.0.0',
  wakeOnly: false, isHub: false, macs: ['AA:BB:CC:DD:EE:FF'], addresses: { tailscale: ['100.64.0.2'], lan: ['192.168.1.20'], subnets: [], wired: true },
  capabilities: { desktop: true, terminal: true, files: true, power: ['lock', 'sleep', 'restart', 'shutdown'], wake: true, message: true, gpu: true, battery: false },
  details: { os: 'Windows 11 Pro' }, devicePrivacy: { allowControl: true, askConsent: false, paused: false }, port: 8765, wakeIp: '', wakePorts: [], tags: ['gaming'], notes: '',
  allowControl: true, askConsent: false, paused: false, blocked: false, createdAt: Date.now() - 864e5 * 30, lastSeen: Date.now() - 7200e3,
  metrics: { ts: Date.now(), cpu: 12, memUsed: 6e9, memTotal: 16e9, disks: [{ mount: 'C:', used: 412e9, total: 931e9 }], netRx: 1e5, netTx: 2e4, tempCpu: 48, tempGpu: 41, uptime: 3600 },
  status: 'online', sessions: 0, rights: R.All,
};

export function Gallery() {
  const [sheet, setSheet] = useState(false);
  const [sw, setSw] = useState(true);
  const [seg, setSeg] = useState('1h');
  const [txt, setTxt] = useState('');
  const ts = Array.from({ length: 60 }, (_, i) => Date.now() - (60 - i) * 60000);
  const variants: Partial<Device>[] = [{}, { name: 'Work laptop', icon: 'laptop', status: 'asleep', metrics: null }, { name: 'Media PC', status: 'waking', wakingAt: Date.now() - 12000, wakedBy: 'Old phone' }, { name: 'NAS', icon: 'hard-drive', status: 'offline', wakeOnly: true }, { name: 'In use', sessions: 1 }, { name: 'Disconnected', blocked: true, status: 'offline' }, { name: 'Hot', metrics: { ...base.metrics!, cpu: 97, tempGpu: 92 } }];
  return (
    <div class="page stack-lg">
      <h1 class="t1">Component gallery</h1>
      <section class="card stack"><h2 class="t3">Buttons</h2>
        <div class="row wrap">{(['primary', 'secondary', 'ghost', 'danger'] as const).map((v) => <Button variant={v}>{v}</Button>)}<Button variant="icon" aria-label="Add"><Plus size={20} /></Button></div>
        <div class="row wrap"><Button variant="primary" size="s">Small</Button><Button variant="primary" size="l">Large</Button><Button variant="primary" loading>Loading</Button><Button variant="primary" disabled>Disabled</Button></div>
      </section>
      <section class="card stack"><h2 class="t3">Status</h2>
        <div class="row wrap">{(['online', 'waking', 'asleep', 'offline'] as const).map((s) => <StatusPill d={{ ...base, status: s }} />)}<StatusPill d={{ ...base, paused: true }} /><StatusPill d={{ ...base, sessions: 1 }} /><StatusPill d={{ ...base, blocked: true }} /></div>
      </section>
      <section><h2 class="t3" style={{ marginBottom: 12 }}>Device cards</h2><div class="grid cards">{variants.map((v) => <DeviceCard d={{ ...base, ...v, id: 'g' + (v.name ?? '') } as Device} now={Date.now()} />)}<CardSkeleton /></div></section>
      <section class="card stack"><h2 class="t3">Meters</h2>
        <div class="stats"><MiniMeter label="CPU" value={12} /><MiniMeter label="RAM" value={84} /><MiniMeter label="Disk" value={97} /></div>
        <div class="meters"><RingGauge label="CPU" value={34} word="busy" /><RingGauge label="Memory" value={82} word="6 of 16 GB" /><RingGauge label="Temp" value={96} text="96 °C" word="hot" /><RingGauge label="GPU" value={null} word="not detected" /></div>
      </section>
      <section class="card stack"><h2 class="t3">Chart</h2><Seg label="Range" value={seg} onChange={setSeg} options={[['1h', '1h'], ['24h', '24h'], ['7d', '7d']]} />
        <Chart ts={ts} max={100} fmt={(v) => Math.round(v) + '%'} series={[{ label: 'CPU', color: 'var(--brand)', values: ts.map((_, i) => 30 + 20 * Math.sin(i / 6)) }, { label: 'GPU', color: 'var(--asleep)', values: ts.map((_, i) => (i > 20 && i < 30 ? null : 50 + 10 * Math.cos(i / 4))) }]} />
        <Chart ts={[]} series={[]} fmt={String} /><Chart ts={[]} series={[]} fmt={String} loading />
      </section>
      <section class="card stack"><h2 class="t3">Fields</h2>
        <TextField label="Name" value={txt} onInput={setTxt} hint="A hint below the field." />
        <TextField label="With error" value="bad" onInput={() => {}} error="That doesn't look right." />
        <Setting title="A switch" desc="With a description"><Switch label="A switch" checked={sw} onChange={setSw} /></Setting>
        <Stepper step={1} total={4} />
        <CodeBlock text="curl -fsSL https://example.invalid/install.sh | sudo sh" />
      </section>
      <section class="stack"><h2 class="t3">Banners</h2>
        <Banner title="Connected via Hub (slower)">Direct connection wasn't possible.</Banner>
        <Banner kind="warn" title="Can't reach your Hub" action={<Button size="s">Retry</Button>}>Check Tailscale.</Banner>
        <Banner kind="danger" title="This device is disconnected" />
      </section>
      <section class="card"><EmptyState title="Let's add your first device." text="An empty state with an illustration." action={<Button variant="primary"><Power size={18} />Primary action</Button>} /></section>
      <section class="card"><ErrorState error={new ApiError('x', "Couldn't reach Gaming PC.", 'It may be asleep.')} onRetry={() => {}} /></section>
      <section class="card stack"><h2 class="t3">Skeleton, toast, sheet</h2><Skeleton h={20} /><Skeleton h={20} w="60%" />
        <div class="row wrap"><Button onClick={() => toast('Gaming PC is awake')}>Success toast</Button><Button onClick={() => toast('Something failed', 'error')}>Error toast</Button><Button onClick={() => toast('FYI', 'info', { label: 'Undo', run: () => {} })}>Info + action</Button><Button onClick={() => setSheet(true)}>Open sheet</Button></div>
      </section>
      {sheet && <Sheet title="Restart Gaming PC?" desc="Anyone using it will lose unsaved work." onClose={() => setSheet(false)} footer={<><Button onClick={() => setSheet(false)}>Cancel</Button><Button variant="danger">Restart</Button></>} />}
    </div>
  );
}
