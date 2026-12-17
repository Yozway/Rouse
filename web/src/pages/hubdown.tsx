import { useEffect, useState } from 'preact/hooks';
import { Button, SunriseArt } from '../ui/kit';
import { reconnectNow } from '../api/live';
import type { ApiError } from '../api/client';

/** Full-screen "can't reach your Hub" state with auto-retry (03 §6.15). */
export function HubDown() {
  const [n, setN] = useState(5);
  useEffect(() => {
    const t = setInterval(() => setN((x) => { if (x <= 1) { retry(); return 5; } return x - 1; }), 1000);
    return () => clearInterval(t);
  }, []);
  const retry = () => { reconnectNow(); fetch('/api/health').then((r) => { if (r.ok) location.reload(); }).catch(() => {}); };
  return (
    <div class="auth">
      <div class="box center" role="alert">
        <div class="row" style={{ justifyContent: 'center' }}><SunriseArt sad /></div>
        <h1 class="t1 mt4">Can't reach Rouse</h1>
        <p class="muted mt2">The most likely reasons:</p>
        <ul class="card mt4" style={{ textAlign: 'left', paddingLeft: 36, lineHeight: '28px' }}>
          <li>Tailscale is off on the device you're holding</li>
          <li>The device you opened is off, asleep or offline</li>
          <li>Rouse was stopped on that device</li>
        </ul>
        <p class="caption mt2">Any device running Rouse can show your dashboard: try another one's address.</p>
        <Button variant="primary" size="l" block class="mt6" onClick={() => { setN(5); retry(); }}>Retry</Button>
        <p class="caption mt2 num" aria-live="polite">Trying again in {n} s</p>
      </div>
    </div>
  );
}

/** No-Hub mode: Tailscale didn't vouch for this browser. */
export function TailscaleBlocked({ err, retry }: { err: ApiError; retry: () => void }) {
  return (
    <div class="auth">
      <div class="box center" role="alert">
        <div class="row" style={{ justifyContent: 'center' }}><SunriseArt sad /></div>
        <h1 class="t1 mt4">{err.message || "Couldn't sign you in"}</h1>
        <p class="muted mt2">{err.hint || 'Rouse signs you in with your Tailscale account.'}</p>
        <ul class="card mt4" style={{ textAlign: 'left', paddingLeft: 36, lineHeight: '28px' }}>
          <li>Open Tailscale on the device you're holding and sign in with your account</li>
          <li>Use the device's Tailscale address (100.x.y.z or its name), not its home-network address</li>
        </ul>
        <Button variant="primary" size="l" block class="mt6" onClick={retry}>Try again</Button>
      </div>
    </div>
  );
}
