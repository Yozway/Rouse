// Checks WCAG 2.2 AA contrast for the token pairs we actually use (03 §3.1), in both themes.
import { readFileSync } from 'node:fs';

const css = readFileSync(new URL('../src/styles/tokens.css', import.meta.url), 'utf8');
function block(sel) {
  const i = css.indexOf(sel);
  const body = css.slice(css.indexOf('{', i) + 1, css.indexOf('}', i));
  return Object.fromEntries([...body.matchAll(/(--[\w-]+):\s*(#[0-9A-Fa-f]{6})/g)].map((m) => [m[1], m[2]]));
}
const dark = block(':root {');
const light = { ...dark, ...block(':root[data-theme="light"] {') };
const lum = (hex) => {
  const [r, g, b] = [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16) / 255).map((c) => (c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4));
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
};
const ratio = (a, b) => { const [x, y] = [lum(a), lum(b)].sort((p, q) => q - p); return (x + 0.05) / (y + 0.05); };
// [foreground, background, minimum]: 4.5 body text, 3 large text / UI parts.
const pairs = [
  ['--text-1', '--bg', 4.5], ['--text-1', '--surface-1', 4.5], ['--text-1', '--surface-2', 4.5], ['--text-1', '--surface-3', 4.5],
  ['--text-2', '--bg', 4.5], ['--text-2', '--surface-1', 4.5], ['--text-2', '--surface-2', 4.5],
  ['--brand', '--bg', 3], ['--brand', '--surface-1', 3], ['--focus', '--bg', 3],
  ['--on-brand', '--brand-a', 4.5], ['--on-brand', '--brand-b', 4.5],
  ['--online', '--surface-1', 3], ['--waking', '--surface-1', 3], ['--asleep', '--surface-1', 3], ['--danger', '--surface-1', 3], ['--danger', '--bg', 3],
  ['--warning', '--surface-1', 3], ['--offline', '--surface-1', 3],
];
let fail = 0;
for (const [name, t] of [['dark', dark], ['light', light]]) {
  for (const [f, b, min] of pairs) {
    const r = ratio(t[f], t[b]);
    const ok = r >= min;
    if (!ok) fail++;
    console.log(`${ok ? 'ok  ' : 'FAIL'} ${name.padEnd(5)} ${f} on ${b}: ${r.toFixed(2)} (needs ${min})`);
  }
}
if (fail) { console.error(`${fail} contrast pair(s) fail.`); process.exit(1); }
