// Area chart in plain SVG (no chart library: keeps the bundle small).
import { useMemo, useRef, useState } from 'preact/hooks';
import type { ComponentChildren } from 'preact';
import { Skeleton } from './kit';

export interface Series { label: string; color: string; values: (number | null)[]; }

export function Chart({ ts, series, max, fmt, loading, empty }: {
  ts: number[]; series: Series[]; max?: number; fmt: (v: number) => string; loading?: boolean; empty?: ComponentChildren;
}) {
  const W = 600, H = 200, P = 4;
  const ref = useRef<HTMLDivElement>(null);
  const [hover, setHover] = useState<number | null>(null);
  const top = useMemo(() => {
    if (max) return max;
    let m = 0;
    for (const s of series) for (const v of s.values) if (v != null && v > m) m = v;
    return m > 0 ? m * 1.15 : 1;
  }, [series, max]);
  if (loading) return <div class="chart"><Skeleton h="100%" r={12} /></div>;
  if (!ts.length) return <div class="chart" style={{ display: 'grid', placeItems: 'center' }}><span class="caption">{empty ?? 'No data yet.'}</span></div>;
  const t0 = ts[0], t1 = ts[ts.length - 1] || t0 + 1;
  const x = (t: number) => ((t - t0) / Math.max(1, t1 - t0)) * W;
  const y = (v: number) => H - P - (v / top) * (H - 2 * P);
  const paths = series.map((s) => {
    let line = '', area = '', start = -1;
    s.values.forEach((v, i) => {
      if (v == null) {
        if (start >= 0) { area += `L${x(ts[i - 1])},${H}L${x(ts[start])},${H}Z`; start = -1; }
        return;
      }
      const cmd = start < 0 ? 'M' : 'L';
      if (start < 0) start = i;
      line += `${cmd}${x(ts[i]).toFixed(1)},${y(v).toFixed(1)}`;
      area += `${cmd}${x(ts[i]).toFixed(1)},${y(v).toFixed(1)}`;
    });
    if (start >= 0) area += `L${x(ts[ts.length - 1])},${H}L${x(ts[start])},${H}Z`;
    return { line, area, color: s.color };
  });
  const move = (e: PointerEvent) => {
    const r = ref.current!.getBoundingClientRect();
    const t = t0 + ((e.clientX - r.left) / r.width) * (t1 - t0);
    let best = 0;
    for (let i = 1; i < ts.length; i++) if (Math.abs(ts[i] - t) < Math.abs(ts[best] - t)) best = i;
    setHover(best);
  };
  const h = hover;
  return (
    <div>
      <div class="chart" ref={ref} onPointerMove={move} onPointerDown={move} onPointerLeave={() => setHover(null)}
        role="img" aria-label={series.map((s) => `${s.label}: latest ${fmtLast(s.values, fmt)}`).join(', ')}>
        <svg viewBox={`0 0 ${W} ${H}`} preserveAspectRatio="none">
          {[0.25, 0.5, 0.75].map((f) => <line class="grid-line" x1="0" x2={W} y1={H * f} y2={H * f} vector-effect="non-scaling-stroke" />)}
          {paths.map((p) => <path d={p.area} fill={p.color} fill-opacity=".16" />)}
          {paths.map((p) => <path d={p.line} fill="none" stroke={p.color} stroke-width="2" vector-effect="non-scaling-stroke" stroke-linejoin="round" />)}
          {h != null && <line x1={x(ts[h])} x2={x(ts[h])} y1="0" y2={H} stroke="var(--text-3)" stroke-width="1" vector-effect="non-scaling-stroke" />}
        </svg>
        {h != null && (
          <div class="tip num" style={{ left: `${(x(ts[h]) / W) * 100}%` }}>
            {series.map((s) => <div><span style={{ color: s.color }}>●</span> {s.label} {s.values[h] == null ? '—' : fmt(s.values[h]!)}</div>)}
            <div class="caption">{new Date(ts[h]).toLocaleString([], { weekday: 'short', hour: '2-digit', minute: '2-digit' })}</div>
          </div>
        )}
      </div>
      {series.length > 1 && <div class="legend mt2">{series.map((s) => <span><i style={{ background: s.color }} />{s.label}</span>)}</div>}
    </div>
  );
}
function fmtLast(v: (number | null)[], f: (n: number) => string) {
  for (let i = v.length - 1; i >= 0; i--) if (v[i] != null) return f(v[i]!);
  return 'no data';
}
