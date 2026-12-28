// Prints what the binary holds, in the CycloneDX format: packaging/sbom.mjs VERSION
// Reads dist/modules.txt and dist/web-licences.json, which packaging/third-party writes.
import { execFileSync } from 'node:child_process';
import { randomUUID } from 'node:crypto';
import { readFileSync } from 'node:fs';

const version = process.argv[2];
const go = readFileSync('dist/modules.txt', 'utf8')
  .split('\n')
  .filter(Boolean)
  .map((line) => line.split('|')[0].split(' '));
go.push(['std', execFileSync('go', ['env', 'GOVERSION'], { encoding: 'utf8' }).trim().replace(/^go/, 'v')]);
const web = Object.entries(JSON.parse(readFileSync('dist/web-licences.json', 'utf8'))).flatMap(([licence, list]) =>
  list.flatMap((p) => p.versions.map((v) => ({ name: p.name, version: v, licence }))),
);
const components = [
  ...go.map(([name, v]) => ({ purl: `pkg:golang/${name}@${v}`, name, version: v })),
  ...web.map((p) => ({
    purl: `pkg:npm/${p.name.replace('@', '%40')}@${p.version}`,
    name: p.name,
    version: p.version,
    licenses: [{ license: { id: p.licence } }],
  })),
].map((c) => ({ type: 'library', 'bom-ref': c.purl, ...c }));

const root = `pkg:github/DIGYSKY/virtualfleet@v${version}`;
console.log(
  JSON.stringify(
    {
      bomFormat: 'CycloneDX',
      specVersion: '1.6',
      // GitHub refuses to attest a list without it.
      serialNumber: `urn:uuid:${randomUUID()}`,
      version: 1,
      metadata: {
        component: {
          type: 'application',
          'bom-ref': root,
          name: 'virtualfleet',
          version,
          purl: root,
          licenses: [{ license: { id: 'AGPL-3.0-only' } }],
        },
      },
      components,
      dependencies: [{ ref: root, dependsOn: components.map((c) => c.purl) }],
    },
    null,
    2,
  ),
);
