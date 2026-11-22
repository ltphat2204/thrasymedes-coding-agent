import assert from 'node:assert/strict';
import { createHash, randomBytes, randomInt, randomUUID } from 'node:crypto';
import { linkSync, lstatSync, readFileSync, realpathSync, unlinkSync, writeFileSync } from 'node:fs';
import { isAbsolute, join, relative, sep } from 'node:path';
import { fileURLToPath } from 'node:url';

const [outputArg] = process.argv.slice(2);
assert(process.argv.length === 3 && isAbsolute(outputArg), 'usage: node seal-holdout.mjs /absolute/private-directory');
const output = realpathSync(outputArg);
const checkout = realpathSync(fileURLToPath(new URL('../../', import.meta.url)));
const contains = (parent, child) => {
  const path = relative(parent, child);
  return !isAbsolute(path) && path !== '..' && !path.startsWith('..' + sep);
};
assert(!contains(checkout, output) && !contains(output, checkout), 'seal directory must be outside the checkout');
const info = lstatSync(outputArg);
assert(info.isDirectory() && info.uid === process.getuid() && (info.mode & 0o077) === 0,
  'seal directory must be private and owned by the custodian');

const sha = (bytes) => createHash('sha256').update(bytes).digest('hex');
const catalog = readFileSync(new URL('../case-catalog.yaml', import.meta.url));
// shortcut: match this catalog's headings; use a YAML parser if its layout changes.
const coding = catalog.toString('utf8').match(/^coding_cases:\n([\s\S]*?)^system_cases:$/m)?.[1] ?? '';
const cases = [...coding.matchAll(/^- id: (.+)$/gm)].map(([, id]) => id);
const families = { BUG: 6, TS: 5, REF: 4, NODE: 3, CTX: 3, FLOW: 3 };
const smoke = ['BUG-04', 'TS-01', 'BUG-01', 'BUG-02', 'BUG-03', 'BUG-06'];
assert(cases.length === 24 && new Set(cases).size === 24 && smoke.every((id) => cases.includes(id)),
  'unexpected coding catalog roster');
for (const [family, count] of Object.entries(families)) {
  const members = cases.filter((id) => new RegExp(`^${family}-[0-9]{2}$`).test(id));
  assert.equal(members.length, count, 'unexpected coding catalog family size');
}
// Do not require a case from every family: five excluded smoke cases are bugs,
// so requiring a bug would publish the only remaining bug's membership.
let holdout;
for (let attempt = 0; attempt < 128; attempt++) {
  const eligible = cases.filter((id) => !smoke.includes(id));
  const draw = Array.from({ length: 6 }, () => eligible.splice(randomInt(eligible.length), 1)[0]);
  if (new Set(draw.map((id) => id.split('-')[0])).size >= 4) {
    holdout = draw;
    break;
  }
}
assert(holdout, 'could not draw a diverse holdout');
const development = cases.filter((id) => !holdout.includes(id));
const sealedAt = new Date().toISOString();
const catalogSha256 = sha(catalog);
const manifest = JSON.stringify({ schema: 'thras.m8.holdout/v1', sealedAt, catalogSha256,
  nonce: randomBytes(32).toString('hex'), holdout, development }) + '\n';
const staging = join(output, '.' + randomUUID());
writeFileSync(staging, manifest, { flag: 'wx', mode: 0o600 });
try {
  // Publish a complete manifest once, without replacing an earlier split.
  linkSync(staging, join(output, 'holdout.private.json'));
} finally {
  unlinkSync(staging);
}
console.log(JSON.stringify({ schema: 'thras.m8.holdout-receipt/v1', sealedAt, sha256: sha(manifest),
  catalogSha256, holdoutCount: holdout.length, developmentCount: development.length }));
