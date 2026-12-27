// Prints the licences of the packages of the web interface, from "pnpm licenses list --json".
import { existsSync, readdirSync, readFileSync } from 'node:fs';
import { join } from 'node:path';

const accepted = new Set(['MIT', 'ISC', 'Apache-2.0', 'BSD-2-Clause', 'BSD-3-Clause', '0BSD', 'OFL-1.1', 'MIT-0', 'CC0-1.0', 'Unlicense', 'BlueOak-1.0.0', 'MPL-2.0']);
const list = Object.entries(JSON.parse(readFileSync(process.argv[2], 'utf8')))
  .flatMap(([licence, packages]) => packages.map((p) => ({ ...p, licence })))
  .sort((a, b) => (a.name < b.name ? -1 : 1));
for (const p of list) {
  if (!accepted.has(p.licence)) {
    throw new Error(`${p.name} has the licence "${p.licence}": check that AGPL-3.0 accepts it`);
  }
  console.log(`\n\n======== ${p.name} ${p.versions.join(', ')} (${p.licence}) ========`);
  const dir = p.paths.find((path) => existsSync(path));
  const files = dir ? readdirSync(dir).filter((f) => /^(licen[sc]e|copying|notice)/i.test(f)) : [];
  if (files.length === 0) {
    console.log(`\n${p.author ? `Copyright ${p.author}. ` : ''}Licence: https://spdx.org/licenses/${p.licence}.html`);
  }
  for (const f of files.sort()) {
    console.log(`\n${readFileSync(join(dir, f), 'utf8')}`);
  }
}
