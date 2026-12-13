// Hash router: #/path/segments. Hash routing works from any static host and inside the Android WebView.
import { signal } from '@preact/signals';

export const route = signal(parse());
window.addEventListener('hashchange', () => { route.value = parse(); });

function parse() {
  const h = location.hash.replace(/^#/, '') || '/';
  const [path, qs] = h.split('?');
  return { path, parts: path.split('/').filter(Boolean).map(decodeURIComponent), query: new URLSearchParams(qs ?? '') };
}

export function go(path: string, replace = false) {
  const h = '#' + path;
  if (replace) history.replaceState(null, '', h); else location.hash = h;
  if (replace) route.value = parse();
}
export const href = (path: string) => '#' + path;
