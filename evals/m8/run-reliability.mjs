import assert from 'node:assert/strict';
import { execFileSync, spawnSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { createReadStream, lstatSync, mkdirSync, readFileSync, realpathSync, writeFileSync } from 'node:fs';
import { isAbsolute, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { checkout, rejectOverlap } from '../ts-01/fixture.mjs';

const [evidenceArg, toolsArg, ...extra] = process.argv.slice(2);
assert(process.platform === 'darwin' && isAbsolute(evidenceArg ?? '') && isAbsolute(toolsArg ?? '') && extra.length === 0,
  'usage on macOS: node run-reliability.mjs /absolute/PRIVATE_PARENT /absolute/ts01-tools');
const parent = realpathSync(evidenceArg);
const tools = realpathSync(toolsArg);
rejectOverlap(parent, checkout);
const info = lstatSync(parent);
assert(info.isDirectory() && info.uid === process.getuid() && (info.mode & 0o077) === 0, 'evidence parent must be private');
const dir = join(parent, 'reliability');
mkdirSync(dir, { mode: 0o700 }); // Exclusive: do not overwrite a previous run.
const source = join(dir, 'source');
mkdirSync(source, { mode: 0o700 });
const exec = (command, args, cwd = checkout) => execFileSync(command, args, { cwd, encoding: 'utf8' }).trim();
const save = (file, text) => writeFileSync(join(dir, file), text, { flag: 'wx', mode: 0o600 });
const digest = async (file) => {
  const hash = createHash('sha256');
  for await (const bytes of createReadStream(file)) hash.update(bytes);
  return hash.digest('hex');
};
const revision = exec('git', ['rev-parse', 'HEAD']);
const archive = join(dir, 'source.tar');
exec('git', ['archive', `--output=${archive}`, revision]);
exec('tar', ['-xf', archive], source);
const binary = join(dir, 'thras');
exec('go', ['build', '-trimpath', '-o', binary, './cmd/thras'], source);
const map = fileURLToPath(new URL('./reliability.md', import.meta.url));
const packages = new Map();
const cases = new Map();
for (const line of readFileSync(map, 'utf8').split('\n').filter((s) => /^\| (SYS-|M8-MEM-)/.test(s))) {
  const [, label, checks] = line.split('|');
  const id = label.trim();
  assert(!cases.has(id), `duplicate reliability case ${id}`);
  cases.set(id, []);
  for (const [, name, pkg = './cmd/thras'] of checks.matchAll(/`(Test\w+)`(?: in `([.\w/]+)`)?/g)) {
    if (!packages.has(pkg)) packages.set(pkg, new Set());
    packages.get(pkg).add(name);
    cases.get(id).push({ pkg, name });
  }
  assert(cases.get(id).length, `no named checks for ${id}`);
}
const catalog = readFileSync(join(source, 'evals/case-catalog.yaml'), 'utf8');
const systemIds = [...catalog.matchAll(/^- id: (SYS-[A-Z]+-\d{2})$/gm)].map(([, id]) => id);
assert.equal(systemIds.length, 20, 'expected 20 system cases in the catalog');
assert.deepEqual([...cases.keys()].sort(), [...systemIds, 'M8-MEM-01'].sort(), 'incomplete reliability map');
const evidence = { revision, referenceBuildSha256: await digest(binary), mapSha256: await digest(map),
  runnerSha256: await digest(fileURLToPath(import.meta.url)), macOS: exec('sw_vers', ['-productVersion']), arch: process.arch,
  go: exec('go', ['version']), node: process.version, tools, results: [], cases: [], pass: false };
const passedByPackage = new Map();
const env = { ...process.env, THRAS_TEST_M2_DEADLINE: '1', THRAS_M7_DEADLINE: '1', THRAS_TS01_TOOLCHAIN: tools };
try {
  for (const [pkg, expected] of packages) {
    const file = `${pkg.split('/').at(-1)}.jsonl`;
    const args = ['test', '-json', '-count=1', '-run', `^(${[...expected].join('|')})$`, pkg];
    const result = spawnSync('go', args, { cwd: source, env, encoding: 'utf8', timeout: 300_000, maxBuffer: 16 * 1024 * 1024 });
    save(file, result.stdout ?? '');
    save(`${file}.stderr`, result.stderr ?? '');
    const events = (result.stdout ?? '').split('\n').filter(Boolean).map(JSON.parse);
    const passed = new Set(events.filter(({ Action }) => Action === 'pass').map(({ Test }) => Test));
    passedByPackage.set(pkg, passed);
    const missing = [...expected].filter((name) => !passed.has(name));
    if (pkg === './cmd/thras' && !passed.has('TestCodeModeStopsWhileAwaitingApproval/timed_out')) {
      missing.push('TestCodeModeStopsWhileAwaitingApproval/timed_out');
    }
    const skipped = events.filter(({ Action }) => Action === 'skip').map(({ Test, Package }) => Test ?? Package);
    evidence.results.push({ pkg, file, sha256: await digest(join(dir, file)), expected: expected.size,
      status: result.status, missing, skipped, pass: result.status === 0 && !missing.length && !skipped.length });
  }
  evidence.cases = [...cases].map(([id, checks]) => ({ id, checks: checks.map(({ pkg, name }) => ({ pkg, name,
    trace: evidence.results.find((result) => result.pkg === pkg)?.file,
    pass: passedByPackage.get(pkg)?.has(name) === true })) }));
  evidence.pass = evidence.results.length === packages.size && evidence.results.every(({ pass }) => pass);
} finally {
  save('summary.json', JSON.stringify(evidence, null, 2) + '\n');
}
console.log(JSON.stringify(evidence));
if (!evidence.pass) process.exitCode = 1;
