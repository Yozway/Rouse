import { useEffect, useState } from 'preact/hooks';
import { Power, Check, MousePointer2 } from 'lucide-preact';
import type { Device } from '../api/types';
import { R, has } from '../api/types';
import { wake, wakeFail, whySheet } from '../lib/actions';
import { Button } from './kit';
import { go } from '../lib/router';

const tips = (d: Device) => [
  d.wakedBy ? `Sending wake-up signal via ${d.wakedBy}` : 'Sending wake-up signal',
  `${d.name} is starting up`,
  'Usually takes 20–60 seconds',
];

/** WakeButton: the signature interaction (03 §6.4). */
export function WakeAction({ d, compact }: { d: Device; compact?: boolean }) {
  const [now, setNow] = useState(Date.now());
  const [justWoke, setJustWoke] = useState(false);
  const waking = d.status === 'waking';
  useEffect(() => {
    if (!waking) return;
    const t = setInterval(() => setNow(Date.now()), 1000);
    return () => { clearInterval(t); if (d.status === 'online') { setJustWoke(true); setTimeout(() => setJustWoke(false), 1500); } };
  }, [waking]);
  const canControl = has(d.rights, R.Control) && d.capabilities?.desktop && !d.wakeOnly;
  if (d.status === 'online') {
    if (justWoke) return <div class="wake"><span class="orb sm done" aria-hidden="true"><Check size={22} /></span><span class="strong">Awake</span></div>;
    if (!canControl) return null;
    return <Button variant="primary" block={!compact} onClick={(e: Event) => { e.stopPropagation(); go(`/d/${d.id}/control`); }}><MousePointer2 size={18} />Take control</Button>;
  }
  if (!has(d.rights, R.Wake) || (!d.macs?.length)) return null;
  const sec = d.wakingAt ? Math.max(0, Math.floor((now - d.wakingAt) / 1000)) : 0;
  if (waking) {
    return (
      <div class="wake" aria-live="polite">
        <span class="orb sm" aria-hidden="true"><span class="ring" /><Power size={20} /></span>
        <div><div class="strong num">Waking… {Math.floor(sec / 60)}:{String(sec % 60).padStart(2, '0')}</div><div class="caption">{tips(d)[Math.floor(sec / 6) % 3]}</div></div>
      </div>
    );
  }
  if (wakeFail.value[d.id]) {
    return (
      <div class="row wrap gap2" onClick={(e) => e.stopPropagation()}>
        <span class="caption danger-text">Didn't wake up</span>
        <Button size="s" variant="primary" onClick={() => wake(d.id)}>Try again</Button>
        <Button size="s" variant="ghost" onClick={() => { whySheet.value = d.id; }}>Why?</Button>
      </div>
    );
  }
  return (
    <div class="wake">
      <button class="orb sm" aria-label={`Wake ${d.name}`} onClick={(e) => { e.stopPropagation(); wake(d.id); }}><Power size={20} /></button>
      <span class="strong">Wake</span>
    </div>
  );
}
