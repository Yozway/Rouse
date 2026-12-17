import { useEffect, useState } from 'preact/hooks';
import { lazy, Suspense } from 'preact/compat';
import { Bell, Activity as ActivityIcon, Settings as SettingsIcon, MonitorSmartphone, Zap } from 'lucide-preact';
import { route, go, href } from './lib/router';
import { token, setToken, setSignedOutHandler, get, post, ApiError, browserName, peerMode } from './api/client';
import { startLive, stopLive, link, loaded, deviceList, me } from './api/live';
import { Toasts, Logo, Spinner } from './ui/kit';
import { PinSheet } from './ui/pin';
import type { Info, AuthResp } from './api/types';
import { DevicesPage } from './pages/devices';
import { DevicePage } from './pages/device';
import { SetupPage, LoginPage, InvitePage } from './pages/auth';
import { HubDown, TailscaleBlocked } from './pages/hubdown';
import { StatusDot } from './ui/status';

const AddDevice = lazy(() => import('./pages/add').then((m) => m.AddDevicePage));
const Alerts = lazy(() => import('./pages/alerts').then((m) => m.AlertsPage));
const ActivityPage = lazy(() => import('./pages/activity').then((m) => m.ActivityPage));
const Automations = lazy(() => import('./pages/automations').then((m) => m.AutomationsPage));
const Settings = lazy(() => import('./pages/settings').then((m) => m.SettingsPage));
const Gallery = lazy(() => import('./pages/gallery').then((m) => m.Gallery));

const nav = [
  { path: '/', label: 'Devices', icon: MonitorSmartphone, match: (p: string) => p === '/' || p.startsWith('/d/') || p.startsWith('/add') },
  { path: '/automations', label: 'Automations', icon: Zap, match: (p: string) => p.startsWith('/automations') },
  { path: '/alerts', label: 'Alerts', icon: Bell, match: (p: string) => p.startsWith('/alerts') },
  { path: '/activity', label: 'Activity', icon: ActivityIcon, match: (p: string) => p.startsWith('/activity') },
  { path: '/settings', label: 'Settings', icon: SettingsIcon, match: (p: string) => p.startsWith('/settings') },
];

export function App() {
  const [info, setInfo] = useState<Info | null>(null);
  const [infoErr, setInfoErr] = useState(false);
  const [tsErr, setTsErr] = useState<ApiError | null>(null);
  const r = route.value;
  const publicRoute = ['setup', 'login', 'invite'].includes(r.parts[0] ?? '');

  useEffect(() => {
    setSignedOutHandler(() => {
      setToken(''); stopLive();
      // With no Hub, Tailscale signs us straight back in (see below).
      if (!(window as any).__rousePeer && !['setup', 'login', 'invite'].includes(route.value.parts[0] ?? '')) go('/login', true);
    });
  }, []);
  // (Re)load Hub info at start and whenever the sign-in changes (setup flips needsSetup).
  useEffect(() => {
    let t = 0;
    const load = () => get<Info>('/api/info').then((i) => { setInfo(i); setInfoErr(false); }).catch(() => { setInfoErr(true); t = window.setTimeout(load, 5000); });
    load();
    return () => clearTimeout(t);
  }, [token.value]);

  // Android app: sign in automatically through the local bridge.
  useEffect(() => {
    const w = window as any;
    if (!token.value && w.RouseAndroid?.localToken) {
      try { const tk = w.RouseAndroid.localToken(); if (tk) setToken(tk); } catch { /* not available */ }
    }
  }, []);

  // No Hub: you are whoever your Tailscale account says.
  const tsLogin = () => {
    setTsErr(null);
    post<AuthResp>('/api/tailscale-login', { browserName: browserName() })
      .then((a) => setToken(a.token))
      .catch((e) => setTsErr(e instanceof ApiError ? e : new ApiError('network', "Couldn't reach Rouse on this device.")));
  };
  useEffect(() => {
    (window as any).__rousePeer = !!info?.peer;
    peerMode.value = !!info?.peer;
    if (info?.peer && !token.value && !tsErr) tsLogin();
  }, [info, token.value]);

  useEffect(() => {
    if (!info) return;
    if (info.peer) {
      if (publicRoute) go('/', true);
      if (token.value) startLive();
      return;
    }
    if (info.needsSetup && !token.value && r.parts[0] !== 'setup') { go('/setup', true); return; }
    if (!token.value && !publicRoute) { go('/login', true); return; }
    if (token.value && !publicRoute) startLive();
  }, [info, token.value, publicRoute]);

  if (r.parts[0] === 'setup') return <><SetupPage info={info} code={r.parts[1] ?? ''} /><Toasts /></>;
  if (r.parts[0] === 'login') return <><LoginPage info={info} /><Toasts /></>;
  if (r.parts[0] === 'invite') return <><InvitePage code={r.parts[1] ?? ''} /><Toasts /></>;
  if (!info) return infoErr ? <HubDown /> : <Boot />;
  if (info.peer && !token.value) return tsErr ? <><TailscaleBlocked err={tsErr} retry={tsLogin} /><Toasts /></> : <Boot />;
  if (link.value === 'down' && !loaded.value) return <HubDown />;
  if (!loaded.value) return <Boot />;

  const p = r.path;
  return (
    <div class="shell">
      <a class="skip" href="#main" onClick={(e) => { e.preventDefault(); document.getElementById('main')?.focus(); }}>Skip to content</a>
      <aside class="sidebar" aria-label="Main">
        <div class="logo"><Logo />Rouse</div>
        <nav class="side-nav">{nav.map((n) => <a href={href(n.path)} aria-current={n.match(p) ? 'page' : undefined}><n.icon size={20} />{n.label}</a>)}</nav>
        <div class="micro" style={{ margin: '24px 12px 4px' }}>Devices</div>
        <div class="side-devices">
          {deviceList.value.slice(0, 12).map((d) => <a href={href('/d/' + d.id)} aria-current={r.parts[1] === d.id ? 'page' : undefined}><StatusDot d={d} /><span class="trunc">{d.name}</span></a>)}
        </div>
        <div class="side-foot caption">
          <div class="row gap2"><span class="pill online" style={{ height: 'auto', padding: 0, background: 'none' }}><span class="dot" /></span>{info.name}</div>
          <div class="faint">Signed in as {me.value?.display || me.value?.username}</div>
        </div>
      </aside>
      <nav class="rail" aria-label="Main">
        <a href={href('/')} aria-label="Rouse home" style={{ minHeight: 48 }}><Logo /></a>
        {nav.map((n) => <a href={href(n.path)} aria-current={n.match(p) ? 'page' : undefined}><n.icon size={22} />{n.label}</a>)}
      </nav>
      <main class="main" id="main" tabIndex={-1}>
        <Suspense fallback={<div class="page"><Spinner /></div>}>
          <Page />
        </Suspense>
      </main>
      <nav class="tabbar" aria-label="Main">
        {nav.map((n) => <a href={href(n.path)} aria-current={n.match(p) ? 'page' : undefined}><n.icon size={22} />{n.label}</a>)}
      </nav>
      <Toasts />
      <PinSheet />
    </div>
  );
}

function Page() {
  const r = route.value;
  switch (r.parts[0]) {
    case undefined: return <DevicesPage />;
    case 'd': return <DevicePage id={r.parts[1]} tab={r.parts[2] ?? 'overview'} />;
    case 'add': return <AddDevice />;
    case 'alerts': return <Alerts tab={r.parts[1] ?? 'rules'} />;
    case 'activity': return <ActivityPage />;
    case 'automations': return <Automations tab={r.parts[1] ?? 'scripts'} />;
    case 'settings': return <Settings section={r.parts[1] ?? ''} />;
    case 'dev': return <Gallery />;
    default: return <div class="page"><h1 class="t1">Page not found</h1><p class="muted mt2"><a href="#/">Go to your devices</a></p></div>;
  }
}

function Boot() {
  return <div class="auth"><div class="col" style={{ alignItems: 'center' }}><Logo size={56} /><Spinner /></div></div>;
}
