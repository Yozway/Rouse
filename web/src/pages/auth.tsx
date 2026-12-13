// Setup (first owner), sign in, and invite acceptance.
import { useEffect, useState } from 'preact/hooks';
import { Check } from 'lucide-preact';
import { post, get, setToken, browserName, ApiError } from '../api/client';
import type { AuthResp, Info } from '../api/types';
import { go } from '../lib/router';
import { Button, Logo, TextField, Banner, Spinner } from '../ui/kit';
import { formatCode } from '../lib/format';
import { useBusy, useTitle } from '../lib/hooks';

function AuthBox({ children }: { children: any }) {
  return <div class="auth"><div class="box">{children}</div></div>;
}

function signedIn(r: AuthResp) {
  setToken(r.token);
  go('/', true);
}

export function SetupPage({ info, code: initial }: { info: Info | null; code: string }) {
  useTitle('Set up');
  const [code, setCode] = useState(formatCode(initial));
  const [user, setUser] = useState('');
  const [pw, setPw] = useState('');
  const [pw2, setPw2] = useState('');
  const [err, setErr] = useState<ApiError | null>(null);
  const [busy, run] = useBusy();
  if (info && !info.needsSetup) {
    return (
      <AuthBox>
        <Logo size={64} />
        <h1 class="t1 mt4">This Hub is already set up</h1>
        <p class="muted mt2">Sign in with your account, or ask the owner for an invite link.</p>
        <Button variant="primary" size="l" block class="mt6" onClick={() => go('/login')}>Sign in</Button>
      </AuthBox>
    );
  }
  const mismatch = pw2 && pw !== pw2 ? "Passwords don't match." : null;
  const submit = (e: Event) => {
    e.preventDefault();
    run(async () => {
      try { signedIn(await post<AuthResp>('/api/setup', { code, username: user.trim(), password: pw, browserName: browserName() })); }
      catch (x) { setErr(x as ApiError); }
    });
  };
  return (
    <AuthBox>
      <Logo size={64} />
      <h1 class="display mt4">Welcome to <span class="grad-text">Rouse</span></h1>
      <p class="muted mt2">Wake, watch, and take control. Create the owner account for this Hub.</p>
      <form class="stack mt6" onSubmit={submit}>
        {err && <Banner kind="danger" title={err.message}>{err.hint}</Banner>}
        <TextField label="Setup code" mono value={code} onInput={(v) => setCode(formatCode(v))} placeholder="XXXX-XXXX-XX" autoComplete="off"
          hint="Shown on the Hub's screen when it starts. Lost it? Run rouse setup-code on the Hub." />
        <TextField label="Username" value={user} onInput={setUser} autoComplete="username" autoCapitalize="none" hint="Letters, numbers, dots, dashes or underscores." />
        <TextField label="Password" type="password" value={pw} onInput={setPw} autoComplete="new-password" hint="At least 8 characters. A short sentence works well." />
        <TextField label="Password again" type="password" value={pw2} onInput={setPw2} autoComplete="new-password" error={mismatch} />
        <Button variant="primary" size="l" block type="submit" loading={busy} disabled={code.length < 12 || user.length < 2 || pw.length < 8 || pw !== pw2}>Create account</Button>
      </form>
    </AuthBox>
  );
}

export function LoginPage({ info }: { info: Info | null }) {
  useTitle('Sign in');
  const [user, setUser] = useState('');
  const [pw, setPw] = useState('');
  const [err, setErr] = useState<ApiError | null>(null);
  const [busy, run] = useBusy();
  useEffect(() => { if (info?.needsSetup) go('/setup', true); }, [info]);
  const submit = (e: Event) => {
    e.preventDefault();
    run(async () => {
      try { signedIn(await post<AuthResp>('/api/login', { username: user.trim(), password: pw, browserName: browserName() })); }
      catch (x) { setErr(x as ApiError); }
    });
  };
  return (
    <AuthBox>
      <Logo size={64} />
      <h1 class="t1 mt4">Sign in to {info?.name ?? 'your Hub'}</h1>
      <p class="muted mt2">Use the account the owner made for you.</p>
      <form class="stack mt6" onSubmit={submit}>
        {err && <Banner kind="danger" title={err.message}>{err.hint}</Banner>}
        <TextField label="Username" value={user} onInput={setUser} autoComplete="username" autoCapitalize="none" />
        <TextField label="Password" type="password" value={pw} onInput={setPw} autoComplete="current-password" />
        <Button variant="primary" size="l" block type="submit" loading={busy} disabled={!user || !pw}>Sign in</Button>
        <p class="caption center">Forgot your password? The owner can reset it, or run <span class="mono">rouse reset-password</span> on the Hub.</p>
      </form>
    </AuthBox>
  );
}

export function InvitePage({ code }: { code: string }) {
  useTitle('Join');
  const [inv, setInv] = useState<{ username: string; display: string; hub: string } | null>(null);
  const [loadErr, setLoadErr] = useState<ApiError | null>(null);
  const [pw, setPw] = useState('');
  const [pw2, setPw2] = useState('');
  const [err, setErr] = useState<ApiError | null>(null);
  const [busy, run] = useBusy();
  useEffect(() => { get<typeof inv>('/api/invite/' + encodeURIComponent(code)).then(setInv).catch(setLoadErr); }, [code]);
  if (loadErr) return <AuthBox><Logo size={64} /><h1 class="t1 mt4">{loadErr.message}</h1><p class="muted mt2">{loadErr.hint}</p><Button class="mt6" onClick={() => go('/login')}>Go to sign in</Button></AuthBox>;
  if (!inv) return <AuthBox><Spinner /></AuthBox>;
  const submit = (e: Event) => {
    e.preventDefault();
    run(async () => {
      try { signedIn(await post<AuthResp>('/api/invite/accept', { code, password: pw, browserName: browserName() })); }
      catch (x) { setErr(x as ApiError); }
    });
  };
  return (
    <AuthBox>
      <Logo size={64} />
      <h1 class="t1 mt4">Join {inv.hub}</h1>
      <p class="muted mt2">You've been invited as <b>{inv.username}</b>. Choose a password to finish.</p>
      <form class="stack mt6" onSubmit={submit}>
        {err && <Banner kind="danger" title={err.message}>{err.hint}</Banner>}
        <TextField label="Password" type="password" value={pw} onInput={setPw} autoComplete="new-password" hint="At least 8 characters." />
        <TextField label="Password again" type="password" value={pw2} onInput={setPw2} autoComplete="new-password" error={pw2 && pw !== pw2 ? "Passwords don't match." : null} />
        <Button variant="primary" size="l" block type="submit" loading={busy} disabled={pw.length < 8 || pw !== pw2}><Check size={18} />Join</Button>
      </form>
    </AuthBox>
  );
}
