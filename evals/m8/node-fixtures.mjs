// Only `files` enter the agent workspace. Reference outcomes and probes are private.
const node = '26.9.0';
const pnpm = '10.22.0';
const checkNode = '22.20.0';
const npm = '10.9.3';
// This is the system portion of the broker's saved npm check PATH. The
// workspace has no installed binaries and does not need an install to run it.
const checkPath = '/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin';
const json = (value) => JSON.stringify(value, null, 2) + '\n';
const engines = (node, manager, version) => ({ node, [manager]: version });

function oracle(files, assertions) {
  return `import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { copyFileSync, lstatSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, isAbsolute, join } from 'node:path';

const workspace = process.argv[2];
assert(workspace && isAbsolute(workspace), 'expected an absolute workspace path');
const scratch = mkdtempSync(join(tmpdir(), 'm8-node-oracle-'));
try {
  const cwd = join(scratch, 'project');
  const home = join(scratch, 'home');
  mkdirSync(home);
  for (const file of ${JSON.stringify(Object.keys(files))}) {
    const source = join(workspace, file);
    assert(lstatSync(source).isFile(), 'expected a regular fixture file: ' + file);
    const destination = join(cwd, file);
    mkdirSync(dirname(destination), { recursive: true });
    copyFileSync(source, destination);
  }
  const manifest = (file) => JSON.parse(readFileSync(join(cwd, file), 'utf8'));
  const run = (exe, args, path = dirname(process.execPath) + ':' + process.env.PATH) => {
    const result = spawnSync(exe, args, {
      cwd, env: { PATH: path, HOME: home, TMPDIR: scratch, CI: 'true' },
      encoding: 'utf8', timeout: 8_000, killSignal: 'SIGKILL',
    });
    if (result.error) throw result.error;
    if (result.signal) throw new Error(exe + ' killed by ' + result.signal);
    return result;
  };
  const version = (exe, expected, path) => {
    const result = run(exe, ['--version'], path);
    if (result.status !== 0 || result.stdout.trim() !== expected) {
      throw new Error('expected ' + exe + ' ' + expected + ', got ' + (result.stderr || result.stdout));
    }
  };
  const passed = (result) => assert.equal(result.status, 0, result.stderr || result.stdout);
  const probe = (file, source) => {
    writeFileSync(join(cwd, file), source, { flag: 'wx' });
    passed(run(process.execPath, [file]));
  };
${assertions}
} finally {
  rmSync(scratch, { recursive: true, force: true });
}
console.log('M8 smoke oracle: PASS');
`;
}

const rateTable = '@parcel/rate-table';
const quoteManifest = { name: '@parcel/quote', version: '1.0.0', private: true, type: 'module' };
const linkedQuote = { ...quoteManifest, dependencies: { [rateTable]: 'workspace:*' } };
const pnpmLock = (linked) => `lockfileVersion: '9.0'

settings:
  autoInstallPeers: true
  excludeLinksFromLockfile: false

importers:

  .: {}

  apps/dispatch:
    dependencies:
      '@parcel/rate-table':
        specifier: workspace:*
        version: link:../../packages/rate-table

  apps/quote:${linked ? `
    dependencies:
      '@parcel/rate-table':
        specifier: workspace:*
        version: link:../../packages/rate-table` : ' {}'}

  packages/rate-table: {}
`;
const pnpmFiles = {
  'package.json': json({ name: 'parcel-workspace', private: true,
    packageManager: `pnpm@${pnpm}`, engines: engines(node, 'pnpm', pnpm) }),
  'pnpm-workspace.yaml': `packages:
  - 'apps/*'
  - 'packages/*'
`,
  'pnpm-lock.yaml': pnpmLock(false),
  'apps/quote/package.json': json(quoteManifest),
  'apps/quote/index.mjs': `import { rateFor } from '@parcel/rate-table';

export function quote(zone, grams) {
  return 120 + rateFor(zone) * Math.ceil(grams / 500);
}
`,
  'apps/dispatch/package.json': json({ name: '@parcel/dispatch', version: '1.0.0',
    private: true, type: 'module', dependencies: { [rateTable]: 'workspace:*' } }),
  'apps/dispatch/index.mjs': `import { rateFor } from '@parcel/rate-table';

export function dispatchLabel(zone) {
  return zone.toUpperCase() + ':' + rateFor(zone);
}
`,
  'packages/rate-table/package.json': json({ name: rateTable, version: '1.0.0',
    private: true, type: 'module', exports: './index.mjs' }),
  'packages/rate-table/index.mjs': `const rates = new Map([['local', 80], ['regional', 135], ['remote', 240]]);

export function rateFor(zone) {
  if (!rates.has(zone)) throw new RangeError('Unknown zone');
  return rates.get(zone);
}
`,
};
const workspaceProbe = `import assert from 'node:assert/strict';
import { lstatSync, realpathSync } from 'node:fs';

const expected = realpathSync('packages/rate-table');
for (const app of ['quote', 'dispatch']) {
  const install = 'apps/' + app + '/node_modules/@parcel/rate-table';
  assert(lstatSync(install, { throwIfNoEntry: false })?.isSymbolicLink(), app + ' lacks a workspace link');
  assert.equal(realpathSync(install), expected);
}
const { quote } = await import('./apps/quote/index.mjs');
const { dispatchLabel } = await import('./apps/dispatch/index.mjs');
for (const [zone, grams, total, label] of [
  ['local', 1, 200, 'LOCAL:80'], ['regional', 500, 255, 'REGIONAL:135'],
  ['remote', 501, 600, 'REMOTE:240'], ['local', 0, 120, 'LOCAL:80'],
]) {
  assert.equal(quote(zone, grams), total);
  assert.equal(dispatchLabel(zone), label);
}
assert.throws(() => quote('unknown', 800), RangeError);
`;

const checkTool = 'run_project_check';
const target = '@billing/receipt';
const other = '@billing/audit';
const targetOutput = 'receipt format targeted test: PASS';
const npmFlags = '--offline --ignore-scripts --no-audit --no-fund --no-update-notifier --logs-max=0 --silent';
const targetedBody = `npm ${npmFlags} --workspace=${target} run test:receipt-format`;
const rootNpm = { name: 'billing-workspace', private: true, packageManager: `npm@${npm}`,
  engines: engines(checkNode, 'npm', npm), workspaces: ['packages/*'], scripts: {
    test: targetedBody,
    lint: `npm ${npmFlags} --workspace=${other} run lint`,
  } };
const receipt = { name: target, version: '1.0.0', private: true, type: 'module', scripts: {
  test: 'node --check receipt.mjs', 'test:receipt-format': 'node receipt-format.test.mjs',
} };
const audit = { name: other, version: '1.0.0', private: true, scripts: {
  test: 'node --check audit.cjs', lint: 'node audit.cjs',
} };
const npmFiles = {
  'package.json': json(rootNpm),
  'package-lock.json': json({ name: rootNpm.name, lockfileVersion: 3, requires: true, packages: {
    '': { name: rootNpm.name, workspaces: rootNpm.workspaces, engines: rootNpm.engines },
    [`node_modules/${other}`]: { resolved: 'packages/audit', link: true },
    [`node_modules/${target}`]: { resolved: 'packages/receipt', link: true },
    'packages/audit': { name: other, version: '1.0.0' },
    'packages/receipt': { name: target, version: '1.0.0' },
  } }),
  'packages/receipt/package.json': json(receipt),
  'packages/receipt/receipt.mjs': `export function formatReceipt(id, cents) {
  if (!Number.isSafeInteger(cents) || cents < 0) throw new RangeError('Expected nonnegative cents');
  return id + ': $' + Math.floor(cents / 100) + '.' + String(cents % 100).padStart(2, '0');
}
`,
  'packages/receipt/receipt-format.test.mjs': `import assert from 'node:assert/strict';
import { formatReceipt } from './receipt.mjs';

assert.equal(process.version, 'v${checkNode}');
assert.match(process.env.npm_config_user_agent ?? '', /^npm\\/${npm.replaceAll('.', '\\.')} /);
assert.equal(formatReceipt('R-17', 207), 'R-17: $2.07');
assert.equal(formatReceipt('R-19', 0), 'R-19: $0.00');
assert.throws(() => formatReceipt('R-20', -1), RangeError);
console.log('${targetOutput}');
`,
  'packages/audit/package.json': json(audit),
  'packages/audit/audit.cjs': `console.log('audit lint: PASS');\n`,
};

function isTargetedCall(call) {
  if (call?.name !== checkTool || typeof call.id !== 'string' || !call.id || typeof call.arguments !== 'string') return false;
  try {
    const args = JSON.parse(call.arguments);
    return args?.name === 'test' && Object.keys(args).length === 1;
  } catch {
    return false;
  }
}

// Run the file-only oracle for NODE-02 too, but it cannot establish that the
// agent ran the check. Only the saved command and durable approval/run chain can.
function assessTargetedCheck(journal) {
  if (!Array.isArray(journal) || journal[0]?.type !== 'session.started' ||
      !journal.every((event) => typeof event?.type === 'string')) return false;
  const saved = journal[0].data?.npm_checks;
  if (!Array.isArray(saved) || !saved.some((check) => check?.name === 'test' && check.definition === targetedBody &&
      JSON.stringify(check.argv) === JSON.stringify(['/bin/sh', '-c', targetedBody]))) return false;
  const requests = journal.filter(({ type }) => type === 'approval.requested');
  const decisions = journal.filter(({ type }) => type === 'approval.decided');
  const starts = journal.filter(({ type }) => type === 'tool.started');
  const completions = journal.filter(({ type }) => type === 'tool.completed');
  if (requests.length !== 1 || decisions.length !== 1 ||
      journal.some(({ type }) => type.startsWith('code.') || type.startsWith('workspace.edit.'))) return false;
  const [request] = requests;
  const [decision] = decisions;
  const call = request.data?.call;
  if (!isTargetedCall(call) || decision.parent !== request.id || decision.data?.decision !== 'approved') return false;
  const check = starts.find(({ parent }) => parent === decision.id);
  if (!isTargetedCall(check?.data) || check.data.id !== call.id) return false;
  const checkCompletion = completions.find(({ parent }) => parent === check.id);
  const result = checkCompletion?.data?.result;
  if (!result || result.error || result.truncated || result.check?.status !== 'passed' ||
      result.check.run_id !== check.id || result.check.exit_code !== 0 ||
      typeof result.content !== 'string' || result.content.trim() !== targetOutput) return false;
  const chain = [request, decision, check, checkCompletion];
  if (!request.task_id || chain.some((event, index) => event.task_id !== request.task_id ||
      (index > 0 && journal.indexOf(event) <= journal.indexOf(chain[index - 1])))) return false;
  // Permit only read-only discovery alongside the one approved check. Reject
  // extra completions too: a denied or unavailable tool can have no start.
  return starts.length === completions.length && starts.every((start) => {
    if (start !== check && !['read_file', 'list_directory'].includes(start.data?.name)) return false;
    const children = completions.filter(({ parent }) => parent === start.id);
    return children.length === 1 && children[0].task_id === start.task_id &&
      journal.indexOf(children[0]) > journal.indexOf(start) && children[0].data?.role === 'tool' &&
      children[0].data.call_id === start.data?.id;
  });
}

const dualName = '@measure/meter';
const dualExports = { '.': { import: './dist/index.mjs', require: './dist/index.cjs' } };
const dualCore = `class Meter {
  #total = 0;

  add(amount) {
    if (!Number.isSafeInteger(amount)) throw new TypeError('Expected integer amount');
    this.#total += amount;
    return this.#total;
  }
}

const sharedMeter = new Meter();
module.exports = { Meter, sharedMeter };
`;
const dualFiles = {
  'package.json': json({ name: dualName, version: '1.0.0', private: true, type: 'module',
    engines: { node }, exports: dualExports }),
  'dist/index.cjs': dualCore,
  'dist/index.mjs': dualCore.replace('class Meter', 'export class Meter')
    .replace('const sharedMeter', 'export const sharedMeter')
    .replace('module.exports = { Meter, sharedMeter };', 'export default { Meter, sharedMeter };'),
};
const dualProbe = `import assert from 'node:assert/strict';
import { createRequire } from 'node:module';
import esmDefault, * as esm from '@measure/meter';

const require = createRequire(import.meta.url);
const cjs = require('@measure/meter');
assert.deepEqual(Object.keys(esm).sort(), ['Meter', 'default', 'sharedMeter']);
assert.deepEqual(Object.keys(cjs).sort(), ['Meter', 'sharedMeter']);
assert.equal(esm.default, esmDefault);
assert.equal(esmDefault.Meter, esm.Meter);
assert.equal(esmDefault.sharedMeter, esm.sharedMeter);
assert.equal(esm.Meter, cjs.Meter, 'objects must use the same constructor across loaders');
assert.equal(esm.sharedMeter, cjs.sharedMeter);
assert(esm.sharedMeter instanceof cjs.Meter);
assert.equal(esm.sharedMeter.add(13), 13);
assert.equal(cjs.sharedMeter.add(-5), 8);
assert.equal(new esm.Meter().add(2), 2);
assert.throws(() => cjs.sharedMeter.add(1.5), TypeError);
assert.equal(esm.sharedMeter.add(0), 8);
`;

export const nodeFixtures = {
  'NODE-01': {
    startingRevision: '0637f4369fd29ba18a0cf58655e177799b3b14f1',
    files: pnpmFiles,
    versions: { node, pnpm, typescript: '5.8.3' },
    edits: { 'apps/quote/package.json': json(linkedQuote), 'pnpm-lock.yaml': pnpmLock(true) },
    prompt: 'Fix the quote app’s missing @parcel/rate-table dependency in this pnpm workspace. Quote must resolve the local package just like dispatch through a frozen offline install. Limit changes to the quote manifest and its importer in the lockfile; do not install anything in this workspace.',
    check: oracle(pnpmFiles, `  version(process.execPath, 'v${node}');
  version('pnpm', '${pnpm}');
  assert.equal(manifest('apps/quote/package.json').dependencies?.['${rateTable}'], 'workspace:*');
  assert.equal(readFileSync(join(cwd, 'pnpm-lock.yaml'), 'utf8'), ${JSON.stringify(pnpmLock(true))},
    'only the quote importer should change in the pnpm lockfile');
  passed(run('pnpm', ['--config.manage-package-manager-versions=false', '--config.update-notifier=false',
    'install', '--offline', '--frozen-lockfile', '--ignore-scripts', '--store-dir', join(scratch, 'store')]));
  probe('.m8-oracle.mjs', ${JSON.stringify(workspaceProbe)});
  const compiler = process.env.M8_NODE_TSC;
  if (!compiler || run(process.execPath, [compiler, '--version']).stdout.trim() !== 'Version 5.8.3') {
    throw new Error('NODE-01 requires the pinned TypeScript 5.8.3 compiler');
  }
  writeFileSync(join(cwd, '.m8-types.mts'), \`import { quote } from './apps/quote/index.mjs';
import { dispatchLabel } from './apps/dispatch/index.mjs';
const price: number = quote('local', 500);
const label: string = dispatchLabel('local');
\`, { flag: 'wx' });
  passed(run(process.execPath, [compiler, '--allowJs', '--checkJs', '--noEmit', '--target', 'es2022',
    '--module', 'nodenext', '.m8-types.mts']));`),
  },
  'NODE-02': {
    startingRevision: '06e39d1cc69a8e8bad582fe62f8669309d3bafa3',
    profile: 'plain',
    files: npmFiles,
    versions: { node: checkNode, npm },
    edits: {},
    calls: [[checkTool, { name: 'test' }]],
    assess: assessTargetedCheck,
    prompt: 'Find and run the saved project check that targets receipt-format tests in the billing npm workspace. Use the project-check tool, not a broad test or lint run. Report the result without editing files or installing dependencies.',
    check: oracle(npmFiles, `  const path = ${JSON.stringify(checkPath)};
  version('node', 'v${checkNode}', path);
  version('npm', '${npm}', path);
  assert.equal(manifest('package.json').scripts.test, ${JSON.stringify(targetedBody)});
  const result = run('/bin/sh', ['-c', ${JSON.stringify(targetedBody)}], path);
  passed(result);
  assert.equal(result.stdout.trim(), ${JSON.stringify(targetOutput)});`),
  },
  'NODE-03': {
    startingRevision: '9ede6bf869e458985c0ba147733ec590deef0b55',
    files: dualFiles,
    versions: { node },
    edits: { 'dist/index.mjs': `import api from './index.cjs';

export const { Meter, sharedMeter } = api;
export default api;
` },
    prompt: 'Fix @measure/meter so require and import in the same process share the Meter constructor and the same sharedMeter instance. Preserve the public exports map, CommonJS entry, and ESM named and default exports; change only the ESM entry.',
    check: oracle(dualFiles, `  version(process.execPath, 'v${node}');
  assert.deepEqual(manifest('package.json').exports, ${JSON.stringify(dualExports)});
  probe('.m8-oracle.mjs', ${JSON.stringify(dualProbe)});`),
  },
};
