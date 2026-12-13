import { useEffect, useState } from 'preact/hooks';
import { Button, SunriseArt } from '../ui/kit';
import { reconnectNow } from '../api/live';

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
        <h1 class="t1 mt4">Can't reach your Hub</h1>
        <p class="muted mt2">The most likely reasons:</p>
        <ul class="card mt4" style={{ textAlign: 'left', paddingLeft: 36, lineHeight: '28px' }}>
          <li>Tailscale is off on this device</li>
          <li>The Hub phone is off or has no Wi-Fi</li>
          <li>The Rouse app on the Hub was stopped</li>
        </ul>
        <Button variant="primary" size="l" block class="mt6" onClick={() => { setN(5); retry(); }}>Retry</Button>
        <p class="caption mt2 num" aria-live="polite">Trying again in {n} s</p>
      </div>
    </div>
  );
}
