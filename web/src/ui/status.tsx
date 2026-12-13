import type { Device } from '../api/types';
export function StatusDot({ d }: { d: Device }) {
  const c = d.blocked ? 'var(--danger)' : d.status === 'online' ? 'var(--online)' : d.status === 'waking' ? 'var(--waking)' : d.status === 'asleep' ? 'var(--asleep)' : 'var(--offline)';
  return <span style={{ width: 8, height: 8, borderRadius: '50%', background: c, flex: 'none' }} aria-label={d.status} role="img" />;
}
