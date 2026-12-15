// Fails the build if the initial JS+CSS (what index.html loads) is over 90 KB gzipped (01-product-spec §NFR).
import { readFileSync, readdirSync } from 'node:fs';
import { gzipSync } from 'node:zlib';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';

// fileURLToPath, not .pathname: on Windows .pathname is "/D:/..." and breaks join().
const dist = fileURLToPath(new URL('../dist/', import.meta.url));
const html = readFileSync(join(dist, 'index.html'), 'utf8');
const initial = [...html.matchAll(/(?:src|href)="\/(assets\/[^"]+\.(?:js|css))"/g)].map((m) => m[1]);
const LIMIT = 90 * 1024;
let total = 0;
for (const f of initial) {
  const gz = gzipSync(readFileSync(join(dist, f))).length;
  total += gz;
  console.log(`${(gz / 1024).toFixed(1).padStart(7)} KB  ${f}`);
}
const lazy = readdirSync(join(dist, 'assets')).filter((f) => /\.(js|css)$/.test(f) && !initial.includes('assets/' + f));
let lazyTotal = 0;
for (const f of lazy) lazyTotal += gzipSync(readFileSync(join(dist, 'assets', f))).length;
console.log(`initial: ${(total / 1024).toFixed(1)} KB gz (limit 90 KB) · lazy chunks: ${(lazyTotal / 1024).toFixed(1)} KB gz in ${lazy.length} files`);
if (total > LIMIT) { console.error('Initial bundle is over budget.'); process.exit(1); }
