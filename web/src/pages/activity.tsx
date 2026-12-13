// Activity timeline (03 §6.13).
import { useEffect, useState } from 'preact/hooks';
import type { Activity } from '../api/types';
import { get, ApiError } from '../api/client';
import { on, deviceList } from '../api/live';
import { route } from '../lib/router';
import { Button, EmptyState, ErrorState, Skeleton } from '../ui/kit';
import { describe, activityIcon, isBad } from './activity-text';
import { ago, abs, groupByDay } from '../lib/format';
import { useNow, useTitle } from '../lib/hooks';

const types: [string, string][] = [['', 'Everything'], ['session', 'Remote sessions'], ['power', 'Power'], ['auth', 'Sign-ins'], ['device', 'Devices'], ['script', 'Scripts'], ['user', 'Users']];

export function ActivityPage() {
  useTitle('Activity');
  const [device, setDevice] = useState(route.value.query.get('device') ?? '');
  const [type, setType] = useState('');
  const [items, setItems] = useState<Activity[] | null>(null);
  const [err, setErr] = useState<ApiError | null>(null);
  const [more, setMore] = useState(true);
  const [loadingMore, setLoadingMore] = useState(false);
  const now = useNow();
  const q = (before = 0) => `/api/activity?${new URLSearchParams({ ...(device && { device }), ...(type && { action: type }), ...(before && { before: String(before) }) })}`;
  const load = () => { setItems(null); setErr(null); get<Activity[]>(q()).then((xs) => { setItems(xs); setMore(xs.length >= 50); }).catch(setErr); };
  useEffect(load, [device, type]);
  useEffect(() => on((t, a: Activity) => {
    if (t !== 'activity') return;
    if ((device && a.deviceId !== device) || (type && !a.action.startsWith(type))) return;
    setItems((xs) => xs && !xs.some((x) => x.id === a.id) ? [a, ...xs] : xs);
  }), [device, type]);
  const loadMore = async () => {
    if (!items?.length) return;
    setLoadingMore(true);
    try { const xs = await get<Activity[]>(q(items[items.length - 1].ts)); setItems([...items, ...xs]); setMore(xs.length >= 50); } finally { setLoadingMore(false); }
  };
  return (
    <div class="page" style={{ maxWidth: 860 }}>
      <div class="topbar"><h1 class="t1">Activity</h1></div>
      <div class="row wrap gap2">
        <select class="input" style={{ width: 'auto', minHeight: 40 }} value={device} onChange={(e) => setDevice((e.target as HTMLSelectElement).value)} aria-label="Device">
          <option value="">All devices</option>
          {deviceList.value.map((d) => <option value={d.id}>{d.name}</option>)}
        </select>
        <select class="input" style={{ width: 'auto', minHeight: 40 }} value={type} onChange={(e) => setType((e.target as HTMLSelectElement).value)} aria-label="Type">
          {types.map(([v, l]) => <option value={v}>{l}</option>)}
        </select>
        <a class="btn s ghost" style={{ marginLeft: 'auto' }} download="rouse-activity.csv" href={csv(items ?? [])}>Export CSV</a>
      </div>
      {err ? <ErrorState error={err} onRetry={load} /> : !items ? <div class="col mt6">{[1, 2, 3, 4, 5].map(() => <Skeleton h={48} />)}</div> :
        items.length === 0 ? <EmptyState title="Nothing here yet" text="Sign-ins, remote sessions and power actions show up here as they happen." /> : (
          <>
            {groupByDay(items).map((g) => (
              <section>
                <h2 class="micro day">{g.label}</h2>
                <div class="card" style={{ padding: '0 16px' }}>
                  {g.items.map((a) => { const I = activityIcon(a); return (
                    <div class="tl-row">
                      <span class={`tl-ico ${isBad(a) ? 'bad' : ''}`}><I size={16} /></span>
                      <div class="grow"><div>{describe(a)}</div><div class="caption" title={abs(a.ts)}>{ago(a.ts, now)}{a.ip && ` · ${a.ip}`}</div></div>
                    </div>
                  ); })}
                </div>
              </section>
            ))}
            {more && <div class="center mt6"><Button loading={loadingMore} onClick={loadMore}>Show older</Button></div>}
          </>
        )}
    </div>
  );
}

function csv(xs: Activity[]) {
  const esc = (s: unknown) => `"${String(s ?? '').replace(/"/g, '""')}"`;
  const rows = [['time', 'user', 'browser', 'ip', 'device', 'action', 'detail', 'result'], ...xs.map((a) => [new Date(a.ts).toISOString(), a.userName, a.sessionName, a.ip, a.deviceName, a.action, a.detail, a.result])];
  return 'data:text/csv;charset=utf-8,' + encodeURIComponent(rows.map((r) => r.map(esc).join(',')).join('\n'));
}
