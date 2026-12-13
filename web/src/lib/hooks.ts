import { useEffect, useRef, useState, useCallback } from 'preact/hooks';
import { get } from '../api/client';

/** useLoad fetches a path and returns {data, error, loading, reload, set}. */
export function useLoad<T>(path: string | null, deps: unknown[] = []) {
  const [data, setData] = useState<T | null>(null);
  const [error, setError] = useState<Error | null>(null);
  const [loading, setLoading] = useState(!!path);
  const [n, setN] = useState(0);
  useEffect(() => {
    if (!path) { setLoading(false); return; }
    const ac = new AbortController();
    setLoading(true);
    get<T>(path, ac.signal).then((d) => { setData(d); setError(null); }).catch((e) => { if (e.name !== 'AbortError') setError(e); }).finally(() => { if (!ac.signal.aborted) setLoading(false); });
    return () => ac.abort();
  }, [path, n, ...deps]);
  const reload = useCallback(() => setN((x) => x + 1), []);
  return { data, error, loading, reload, set: setData };
}

/** useNow re-renders every `ms` so relative times stay fresh. */
export function useNow(ms = 30000) {
  const [now, setNow] = useState(Date.now());
  useEffect(() => { const t = setInterval(() => setNow(Date.now()), ms); return () => clearInterval(t); }, [ms]);
  return now;
}

/** useBusy wraps an async action so buttons can show a loading state. */
export function useBusy() {
  const [busy, setBusy] = useState(false);
  const mounted = useRef(true);
  useEffect(() => () => { mounted.current = false; }, []);
  const run = useCallback(async <T,>(f: () => Promise<T>) => {
    setBusy(true);
    try { return await f(); } finally { if (mounted.current) setBusy(false); }
  }, []);
  return [busy, run] as const;
}

export function useTitle(t: string) {
  useEffect(() => { document.title = t ? `${t} · Rouse` : 'Rouse'; }, [t]);
}
