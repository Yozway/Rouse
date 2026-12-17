// Core UI components (03 §5). All states are shown in the dev gallery (#/dev/gallery).
import type { ComponentChildren, ButtonHTMLAttributes } from 'preact';
import { useEffect, useRef, useState, useId } from 'preact/hooks';
import { Check, Copy, Moon, Pause, CircleExclamationPoint, Info, TriangleExclamationPoint, X, Ellipsis, Ban } from 'lucide-preact';
import { toasts, dismiss } from '../lib/toast';
import type { Device } from '../api/types';
import { iconFor } from './icons';
import { level, pct } from '../lib/format';

type BtnProps = Omit<ButtonHTMLAttributes<HTMLButtonElement>, 'type' | 'size'> & { target?: string; rel?: string;
  variant?: 'primary' | 'secondary' | 'ghost' | 'danger' | 'icon'; size?: 's' | 'm' | 'l'; loading?: boolean; block?: boolean;
  disabled?: boolean; type?: 'button' | 'submit'; href?: string;
};
export function Button({ variant = 'secondary', size = 'm', loading, block, class: cls, children, disabled, href, type = 'button', ...rest }: BtnProps) {
  const c = ['btn', variant, size !== 'm' && size, block && 'block', loading && 'loading', cls].filter(Boolean).join(' ');
  if (href) return <a class={c} href={href} {...(rest as any)}>{children}</a>;
  return (
    <button type={type} class={c} disabled={disabled || loading} aria-busy={loading || undefined} {...rest}>
      {loading && <span class="spin" aria-hidden="true" />}
      {variant === 'icon' ? children : <span class="row gap2">{children}</span>}
    </button>
  );
}
export const Spinner = ({ size = 18 }: { size?: number }) => <span class="spin" style={{ width: size, height: size }} role="status" aria-label="Loading" />;

export function Logo({ size = 28 }: { size?: number }) {
  return <img src="/icon.svg" width={size} height={size} alt="" />;
}

/** StatusPill: always icon + text, never colour alone. */
export function StatusPill({ d }: { d: Device }) {
  if (d.blocked) return <span class="pill blocked"><Ban size={14} />Disconnected</span>;
  if (d.status === 'online' && d.sessions > 0) return <span class="pill inuse"><span class="dot" />In use</span>;
  if (d.status === 'online' && (d.paused || d.devicePrivacy?.paused)) return <span class="pill"><Pause size={14} />Paused</span>;
  switch (d.status) {
    case 'online': return <span class="pill online"><span class="dot" />Online</span>;
    case 'waking': return <span class="pill waking"><span class="spin" style={{ width: 12, height: 12, borderWidth: 2 }} />Waking…</span>;
    case 'asleep': return <span class="pill asleep"><Moon size={14} />Asleep</span>;
    default: return <span class="pill"><span class="dot" />Offline</span>;
  }
}
export function DeviceIcon({ d, lg }: { d: Device; lg?: boolean }) {
  const I = iconFor(d.icon, d.platform, d.details?.model);
  const st = d.blocked ? 'blocked' : d.status;
  return <span class={`dicon ${st} ${lg ? 'lg' : ''}`} aria-hidden="true"><I size={lg ? 28 : 22} strokeWidth={1.75} /></span>;
}

/** MiniMeter: label, value, 4 px bar. */
export function MiniMeter({ label, value, text, word }: { label: string; value: number | null | undefined; text?: string; word?: string }) {
  const lv = level(value);
  return (
    <div class={`mini ${lv}`}>
      <div class="micro">{label}</div>
      <div class="v">{text ?? pct(value)}{word && <span class="caption"> {word}</span>}</div>
      <div class="bar"><i style={{ width: `${Math.max(0, Math.min(100, value ?? 0))}%` }} /></div>
    </div>
  );
}

/** RingGauge: value in the centre and a friendly word underneath. */
export function RingGauge({ label, value, text, word }: { label: string; value: number | null | undefined; text?: string; word?: string }) {
  const r = 44, c = 2 * Math.PI * r;
  const v = Math.max(0, Math.min(100, value ?? 0));
  return (
    <div class={`ring-gauge ${level(value)}`}>
      <svg viewBox="0 0 104 104" role="img" aria-label={`${label} ${text ?? pct(value)}`}>
        <circle class="track" cx="52" cy="52" r={r} fill="none" stroke-width="8" />
        <circle class="fill" cx="52" cy="52" r={r} fill="none" stroke-width="8" stroke-linecap="round"
          stroke-dasharray={c} stroke-dashoffset={value == null ? c : c * (1 - v / 100)} transform="rotate(-90 52 52)" />
        <text x="52" y="58" text-anchor="middle" class="val" fill="currentColor" style={{ fontSize: '20px', fontWeight: 650 }}>{text ?? pct(value)}</text>
      </svg>
      <div class="micro">{label}</div>
      {word && <div class="caption">{word}</div>}
    </div>
  );
}

export function Switch({ checked, onChange, label, disabled }: { checked: boolean; onChange: (v: boolean) => void; label: string; disabled?: boolean }) {
  return <button type="button" role="switch" class="switch" aria-checked={checked} aria-label={label} disabled={disabled} onClick={() => onChange(!checked)} />;
}
export function Setting({ title, desc, children }: { title: ComponentChildren; desc?: ComponentChildren; children: ComponentChildren }) {
  return (
    <div class="setting">
      <div class="grow"><div class="strong">{title}</div>{desc && <div class="caption">{desc}</div>}</div>
      {children}
    </div>
  );
}

export function Field({ label, hint, error, children }: { label: string; hint?: ComponentChildren; error?: string | null; children: (id: string, describedBy: string) => ComponentChildren }) {
  const id = useId();
  return (
    <div class="field">
      <label for={id}>{label}</label>
      {children(id, id + '-h')}
      {error ? <div class="err" id={id + '-h'} role="alert"><CircleExclamationPoint size={14} />{error}</div> : hint ? <div class="hint" id={id + '-h'}>{hint}</div> : null}
    </div>
  );
}
/** TextField is the common Field+input pair. */
export function TextField({ label, hint, error, value, onInput, type = 'text', mono, ...rest }: {
  label: string; hint?: ComponentChildren; error?: string | null; value: string; onInput: (v: string) => void; type?: string; mono?: boolean;
} & { placeholder?: string; autoComplete?: string; autoCapitalize?: string; inputMode?: string; maxLength?: number; disabled?: boolean }) {
  return (
    <Field label={label} hint={hint} error={error}>
      {(id, h) => <input id={id} aria-describedby={h} aria-invalid={!!error} class={`input ${mono ? 'mono' : ''}`} type={type as any} value={value} onInput={(e) => onInput((e.target as HTMLInputElement).value)} {...(rest as any)} />}
    </Field>
  );
}

export function Seg<T extends string>({ value, options, onChange, label }: { value: T; options: [T, string][]; onChange: (v: T) => void; label: string }) {
  return (
    <div class="seg" role="group" aria-label={label}>
      {options.map(([v, l]) => <button type="button" aria-pressed={v === value} onClick={() => onChange(v)}>{l}</button>)}
    </div>
  );
}

/** Sheet: bottom sheet on phones, centred dialog on desktop. Escape closes; focus is trapped. */
export function Sheet({ title, desc, onClose, children, footer, wide }: { title: ComponentChildren; desc?: ComponentChildren; onClose: () => void; children?: ComponentChildren; footer?: ComponentChildren; wide?: boolean }) {
  const ref = useRef<HTMLDivElement>(null);
  const id = useId();
  useEffect(() => {
    const prev = document.activeElement as HTMLElement | null;
    const el = ref.current!;
    const first = el.querySelector<HTMLElement>('input, textarea, select, button.primary, button:not(.btn.icon)') ?? el;
    first.focus();
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') { e.stopPropagation(); onClose(); }
      if (e.key === 'Tab') {
        const f = Array.from(el.querySelectorAll<HTMLElement>('a[href], button:not([disabled]), input, select, textarea, [tabindex]:not([tabindex="-1"])'));
        if (!f.length) return;
        const a = f[0], b = f[f.length - 1];
        if (e.shiftKey && document.activeElement === a) { e.preventDefault(); b.focus(); }
        else if (!e.shiftKey && document.activeElement === b) { e.preventDefault(); a.focus(); }
      }
    };
    document.addEventListener('keydown', onKey, true);
    document.body.style.overflow = 'hidden';
    return () => { document.removeEventListener('keydown', onKey, true); document.body.style.overflow = ''; prev?.focus?.(); };
  }, []);
  return (
    <div class="scrim" onClick={(e) => { if (e.target === e.currentTarget) onClose(); }}>
      <div class={`sheet ${wide ? 'wide' : ''}`} role="dialog" aria-modal="true" aria-labelledby={id} ref={ref} tabIndex={-1}>
        <div class="grab" />
        <div class="row between top">
          <h2 class="t2" id={id}>{title}</h2>
          <Button variant="icon" size="s" aria-label="Close" onClick={onClose}><X size={20} /></Button>
        </div>
        {desc && <p class="muted mt2">{desc}</p>}
        {children && <div class="mt4">{children}</div>}
        {footer && <div class="foot">{footer}</div>}
      </div>
    </div>
  );
}

// Menus that open upwards sit in scrolling bars (the phone remote-control bar),
// which would clip them, so they are placed on the page instead.
function upPos(el: HTMLElement | null) {
  if (!el) return undefined;
  const r = el.getBoundingClientRect();
  return { position: 'fixed', top: 'auto', bottom: Math.max(4, innerHeight - r.top + 4), right: Math.max(4, innerWidth - r.right), maxHeight: Math.max(120, r.top - 8), overflowY: 'auto' } as const;
}

export function Menu({ label = 'More actions', children, up, icon }: { label?: string; children: ComponentChildren; up?: boolean; icon?: ComponentChildren }) {
  const [open, setOpen] = useState(false);
  const ref = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (!open) return;
    const close = (e: Event) => { if (!ref.current?.contains(e.target as Node)) setOpen(false); };
    const key = (e: KeyboardEvent) => { if (e.key === 'Escape') setOpen(false); };
    document.addEventListener('pointerdown', close);
    document.addEventListener('keydown', key);
    ref.current?.querySelector<HTMLElement>('.menu button, .menu a')?.focus();
    return () => { document.removeEventListener('pointerdown', close); document.removeEventListener('keydown', key); };
  }, [open]);
  return (
    <div class="menu-wrap" ref={ref} onClick={(e) => e.stopPropagation()}>
      <Button variant="icon" aria-label={label} aria-haspopup="menu" aria-expanded={open} onClick={() => setOpen(!open)}>{icon ?? <Ellipsis size={20} />}</Button>
      {open && <div class={`menu ${up ? 'up' : ''}`} role="menu" onClick={() => setOpen(false)} style={up ? upPos(ref.current) : undefined}>{children}</div>}
    </div>
  );
}

export function CodeBlock({ text }: { text: string }) {
  const [copied, setCopied] = useState(false);
  return (
    <div class="code">
      <pre>{text}</pre>
      <Button variant="ghost" onClick={async () => { await copyText(text); setCopied(true); setTimeout(() => setCopied(false), 2000); }} aria-live="polite">
        {copied ? <><Check size={18} />Copied</> : <><Copy size={18} />Copy</>}
      </Button>
    </div>
  );
}
export async function copyText(t: string) {
  try { await navigator.clipboard.writeText(t); return; } catch { /* http: fall back */ }
  const ta = document.createElement('textarea');
  ta.value = t; ta.style.position = 'fixed'; ta.style.opacity = '0';
  document.body.appendChild(ta); ta.select(); document.execCommand('copy'); ta.remove();
}

export function QRCard({ data, code, expiresAt, onRenew }: { data: string; code?: string; expiresAt?: number; onRenew?: () => void }) {
  const [now, setNow] = useState(Date.now());
  useEffect(() => { const t = setInterval(() => setNow(Date.now()), 1000); return () => clearInterval(t); }, []);
  const left = expiresAt ? Math.max(0, expiresAt - now) : 1;
  const src = `/api/qr?data=${encodeURIComponent(data)}&access_token=${encodeURIComponent(localStorage.getItem('rouse.token') ?? '')}`;
  return (
    <div class="col" style={{ alignItems: 'center' }}>
      <div class="qr" style={{ opacity: left ? 1 : .3 }}>
        <img src={src} alt="QR code" />
        {code && <div class="mono" style={{ fontSize: '18px', fontWeight: 600, color: '#12151C' }}>{code}</div>}
      </div>
      {expiresAt && (left ? <div class="caption num">Expires in {Math.floor(left / 60000)}:{String(Math.floor(left / 1000) % 60).padStart(2, '0')}</div>
        : <Button variant="primary" onClick={onRenew}>New code</Button>)}
    </div>
  );
}

export function EmptyState({ title, text, action, art = true }: { title: string; text: ComponentChildren; action?: ComponentChildren; art?: boolean }) {
  return (
    <div class="empty">
      {art && <SunriseArt />}
      <h2 class="t2">{title}</h2>
      <p>{text}</p>
      {action}
    </div>
  );
}
export function SunriseArt({ sad }: { sad?: boolean }) {
  return (
    <svg class="art" viewBox="0 0 160 110" fill="none" aria-hidden="true">
      <defs><linearGradient id="sg" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stop-color="var(--brand-a)" /><stop offset="1" stop-color="var(--brand-b)" /></linearGradient></defs>
      <path d="M40 80a40 40 0 0 1 80 0" stroke="url(#sg)" stroke-width="3" stroke-linecap="round" />
      {[[80, 22, 80, 12], [48, 34, 41, 27], [112, 34, 119, 27], [32, 60, 22, 57], [128, 60, 138, 57]].map(([a, b, c, d]) => <path d={`M${a} ${b}L${c} ${d}`} stroke="url(#sg)" stroke-width="3" stroke-linecap="round" />)}
      <path d="M12 80h136" stroke="var(--border)" stroke-width="3" stroke-linecap="round" />
      {sad ? <path d="M68 72q12-8 24 0" stroke="url(#sg)" stroke-width="3" stroke-linecap="round" />
        : <><rect x="20" y="88" width="30" height="18" rx="3" stroke="var(--text-3)" stroke-width="2" /><rect x="66" y="90" width="28" height="16" rx="3" stroke="var(--text-3)" stroke-width="2" /><rect x="112" y="86" width="16" height="22" rx="3" stroke="var(--text-3)" stroke-width="2" /></>}
    </svg>
  );
}

export function Skeleton({ h = 16, w = '100%', r }: { h?: number | string; w?: number | string; r?: number }) {
  return <div class="sk" style={{ height: h, width: w, borderRadius: r }} aria-hidden="true" />;
}
export function CardSkeleton() {
  return (
    <div class="card dcard" aria-busy="true">
      <div class="row"><Skeleton h={40} w={40} r={12} /><div class="grow col gap2"><Skeleton h={18} w="60%" /><Skeleton h={14} w="30%" /></div></div>
      <div class="stats"><Skeleton h={44} /><Skeleton h={44} /><Skeleton h={44} /></div>
      <Skeleton h={44} r={12} />
    </div>
  );
}

export function Banner({ kind = 'info', title, children, action }: { kind?: 'info' | 'warn' | 'danger'; title: ComponentChildren; children?: ComponentChildren; action?: ComponentChildren }) {
  const I = kind === 'info' ? Info : kind === 'warn' ? TriangleExclamationPoint : CircleExclamationPoint;
  return (
    <div class={`banner ${kind}`} role={kind === 'danger' ? 'alert' : 'status'}>
      <I size={20} />
      <div class="grow"><div>{title}</div>{children && <div class="caption">{children}</div>}</div>
      {action}
    </div>
  );
}

/** ErrorState: what happened + what to do + a button (never a dead end). */
export function ErrorState({ error, onRetry }: { error: Error | null; onRetry?: () => void }) {
  const hint = (error as any)?.hint as string | undefined;
  return (
    <div class="empty">
      <SunriseArt sad />
      <h2 class="t2">{error?.message ?? 'Something went wrong.'}</h2>
      {hint && <p>{hint}</p>}
      {onRetry && <Button variant="primary" onClick={onRetry}>Try again</Button>}
    </div>
  );
}

export function Toasts() {
  return (
    <div class="toasts" aria-live="polite">
      {toasts.value.map((t) => (
        <div class={`toast ${t.kind}`} key={t.id} role={t.kind === 'error' ? 'alert' : 'status'}>
          {t.kind === 'error' ? <CircleExclamationPoint size={20} /> : t.kind === 'info' ? <Info size={20} /> : <Check size={20} />}
          <span class="grow">{t.text}</span>
          {t.action && <Button size="s" variant="ghost" onClick={() => { t.action!.run(); dismiss(t.id); }}>{t.action.label}</Button>}
          <Button variant="icon" size="s" aria-label="Dismiss" onClick={() => dismiss(t.id)}><X size={16} /></Button>
        </div>
      ))}
    </div>
  );
}

export function Stepper({ step, total }: { step: number; total: number }) {
  return (
    <div class="row gap2">
      <div class="stepper" aria-hidden="true">{Array.from({ length: total }, (_, i) => <i class={i === step ? 'on' : ''} />)}</div>
      <span class="caption">Step {step + 1} of {total}</span>
    </div>
  );
}
