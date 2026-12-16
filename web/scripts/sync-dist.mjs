// Copies web/dist into internal/webui/dist (embedded by Go). Old files there are
// replaced so stale hashed assets don't pile up. `--clean` only empties it.
import { cpSync, existsSync, mkdirSync, readdirSync, rmSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = fileURLToPath(new URL('../../', import.meta.url));
const src = join(root, 'web', 'dist');
const dst = join(root, 'internal', 'webui', 'dist');

mkdirSync(dst, { recursive: true });
for (const f of readdirSync(dst)) {
  if (f !== '.keep') rmSync(join(dst, f), { recursive: true, force: true });
}
if (!process.argv.includes('--clean')) {
  if (!existsSync(join(src, 'index.html'))) {
    console.error('web/dist is missing. Run `npm run build` in web/ first.');
    process.exit(1);
  }
  cpSync(src, dst, { recursive: true });
}
writeFileSync(join(dst, '.keep'), '');
console.log(process.argv.includes('--clean') ? 'internal/webui/dist emptied' : 'dashboard copied to internal/webui/dist');
