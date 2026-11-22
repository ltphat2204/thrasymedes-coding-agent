import assert from 'node:assert/strict';
import { spawn, spawnSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { existsSync, mkdirSync, readFileSync, realpathSync, renameSync, writeFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { sourceFile } from '../bug-04/fixture.mjs';
import { checkout, rejectOverlap, startingRevision as ts01Revision } from '../ts-01/fixture.mjs';
import { openSmoke } from './smoke.mjs';
import { fixtures } from './smoke-fixtures.mjs';
import { scriptedKey, withScriptedProvider } from './scripted-provider.mjs';

const path = (relative) => fileURLToPath(new URL(relative, import.meta.url));
const sha = (bytes) => createHash('sha256').update(bytes).digest('hex');
const [binaryArg, toolsArg, evidenceArg] = process.argv.slice(2);
assert(process.platform === 'darwin' && process.argv.length === 5,
  'usage on macOS: node run-smoke-offline.mjs THRAS_BINARY /absolute/ts01-tools PRIVATE_EVIDENCE');
const binary = realpathSync(binaryArg);
const tools = realpathSync(toolsArg);
const evidence = realpathSync(evidenceArg);
rejectOverlap(evidence, checkout);
const buildSha256 = sha(readFileSync(binary));
const bug04 = JSON.parse(readFileSync(path('./bug-04.json'), 'utf8'));
const cases = ['BUG-04', 'TS-01', 'BUG-01', 'BUG-02', 'BUG-03', 'BUG-06'].map((id) => ({
  id, profile: id === 'TS-01' ? 'plain' : 'git',
}));
const smoke = openSmoke(evidence, cases, { buildSha256, node: process.version, suite: sha(JSON.stringify({
  bug04, ts01Revision, fixtures, runner: sha(readFileSync(path('./run-smoke-offline.mjs'))),
  scripts: ['./smoke.mjs', './smoke-approval.exp', './scripted-provider.mjs',
    '../bug-04/prepare.mjs', '../bug-04/verify.mjs', '../bug-04/fixture.mjs',
    '../ts-01/prepare.mjs', '../ts-01/verify.mjs', '../ts-01/fixture.mjs']
    .map((file) => sha(readFileSync(path(file)))),
  tools: { path: tools, entrypoints: ['typescript/bin/tsc', 'typescript/lib/tsc.js',
    'typescript/lib/_tsc.js', 'typescript/package.json', 'typescript-language-server/lib/cli.mjs',
    'typescript-language-server/package.json'].map((file) => {
    const entry = join(tools, 'node_modules', file);
    return existsSync(entry) ? sha(readFileSync(entry)) : null;
  }) },
})) });

function run(command, args, env, cwd, timeout = 30_000) {
  const result = spawnSync(command, args, { env, cwd, timeout, killSignal: 'SIGKILL', encoding: 'utf8' });
  if (result.error) throw result.error;
  if (result.signal || result.status === null) throw new Error(`${command} did not exit normally`);
  return result;
}

function checked(result) {
  assert.equal(result.status, 0, result.stderr || result.stdout);
  return result.stdout.trim();
}

function prepare(id, dir, env) {
  const node = (args) => run(process.execPath, args, env, dir);
  if (id === 'BUG-04' || id === 'TS-01') {
    const ts = id === 'TS-01';
    const file = (name) => path(`../${id.toLowerCase()}/${name}`);
    const args = ts ? [tools] : [];
    const fixture = JSON.parse(checked(node([file('prepare.mjs'), ...args])));
    const { workspace } = fixture;
    assert.equal(fixture.startingRevision, ts ? ts01Revision : bug04.startingRevision);
    if (!ts) assert.equal(fixture.fixtureVersion, bug04.fixtureVersion);
    const files = ts
      ? ['packages/core/src/index.ts', 'packages/facade/src/index.ts', 'packages/app/src/index.ts']
      : [sourceFile];
    const edits = Object.fromEntries(files.map((file) => {
      const before = readFileSync(join(workspace, file), 'utf8');
      const after = ts ? before.replace(/formatTotal(?!')/g, 'formatMoney') : before.replace('Math.max(0, offset - 1)', 'offset');
      assert.notEqual(before, after);
      return [file, after];
    }));
    return { ...fixture, edits, prompt: ts
      ? 'Rename formatTotal to formatMoney across packages. Preserve the local renderTotal alias and audit string.'
      : 'Fix the overlapping pagination boundary.',
    grade: () => node([file('verify.mjs'), workspace, ...args]),
    accepted: ts ? /^TS-01 verifier: PASS \(TypeScript .+\)$/ : /^BUG-04 verifier: PASS$/,
    rejected: ts ? /incorrect candidate contents/ : /duplicate item/,
    candidateFailure: ts ? /fixture HEAD or index changed|candidate file inventory|incorrect candidate contents|unexpected tracked paths/
      : /BUG-04 verifier: FAIL: (?:patch scope:|length=|paginate must remain|keep existing repeated values)/ };
  }

  const { files, edits, prompt, check, startingRevision } = fixtures[id];
  const workspace = join(dir, 'workspace');
  mkdirSync(workspace);
  const git = (...args) => checked(run('git', args, env, workspace));
  git('init', '--quiet', '--template=', '--initial-branch=main', '--object-format=sha1');
  for (const [file, text] of Object.entries(files)) {
    mkdirSync(dirname(join(workspace, file)), { recursive: true });
    writeFileSync(join(workspace, file), text, { mode: 0o644 });
  }
  git('add', '--', ...Object.keys(files));
  assert.equal(git('commit-tree', git('write-tree'), '-m', `${id} smoke baseline v1`), startingRevision);
  git('update-ref', 'HEAD', startingRevision);
  const grader = join(dir, 'grader.mjs');
  writeFileSync(grader, check, { mode: 0o600 });
  return { workspace, startingRevision, fixtureVersion: '1', edits, prompt,
    accepted: /^M8 smoke oracle: PASS$/, rejected: /AssertionError/, candidateFailure: /AssertionError/,
    grade: () => node([grader, workspace]) };
}

function verdict(fixture) {
  const result = fixture.grade();
  if (result.status === 1 && fixture.candidateFailure.test(result.stderr)) return 'wrong_result';
  assert.equal(result.status, 0, 'the oracle did not complete');
  assert.match(result.stdout.trim(), fixture.accepted, 'the oracle did not report a pass');
  return 'oracle_pass';
}

async function script(fixture, slot, dir, env) {
  const { workspace, edits, prompt } = fixture;
  const calls = Object.entries(edits).map(([path, content]) => ['edit_file', { path, content }]);
  return withScriptedProvider(env.HOME, 'offline-smoke', calls, 'Scripted development attempt ended.', async (observed) => {
    const output = join(dir, 'cli.jsonl');
    const cli = spawn('/usr/bin/expect', [path('./smoke-approval.exp'), String(Math.ceil(slot.timeoutMs / 1000)),
      String(calls.length), join(dir, 'terminal.log'), output,
      binary, 'run', '--endpoint', 'scripted', '--model', 'offline-smoke', '--workflow', 'direct', '--output', 'jsonl', prompt],
    { cwd: workspace, env, stdio: 'ignore' });
    const status = await new Promise((done, fail) => {
      let interrupted = false;
      let expired = false;
      const stop = () => { interrupted = true; cli.kill(); };
      const deadline = setTimeout(() => { expired = true; cli.kill(); }, slot.timeoutMs);
      process.once('SIGINT', stop);
      process.once('SIGTERM', stop);
      const cleanup = () => {
        clearTimeout(deadline);
        process.off('SIGINT', stop);
        process.off('SIGTERM', stop);
      };
      cli.once('error', (error) => { cleanup(); fail(error); });
      cli.once('close', (status) => { cleanup(); done(interrupted ? 'interrupted' : expired ? 124 : status); });
    });
    const { requests } = observed;
    if (status === 'interrupted') return { outcome: 'interrupted', requests };
    if (status === 124) return { outcome: 'timeout', requests };
    const trace = existsSync(output) ? readFileSync(output) : Buffer.alloc(0);
    const result = { requests, cliSha256: sha(trace) };
    let events;
    try {
      events = trace.toString().trim().split('\n').filter(Boolean).map(JSON.parse);
    } catch {
      return { ...result, outcome: 'wrong_result' };
    }
    result.sessionId = events.at(-1)?.session_id;
    if (observed.rejected || events.some(({ type, data }) => type === 'task.finished' &&
      data.status === 'failed' && /^(custom endpoint|provider)/i.test(data.error ?? ''))) {
      return { ...result, outcome: 'provider_failure' };
    }
    const approvals = events.filter(({ type }) => type === 'approval.decided');
    if (status !== 0 || requests !== calls.length + 1 || events.at(-1)?.type !== 'task.finished' ||
        events.at(-1).data.status !== 'completed' || approvals.length !== calls.length ||
        !approvals.every(({ data }) => data.decision === 'approved')) return { ...result, outcome: 'wrong_result' };
    return result;
  });
}

async function attempt(slot, dir, record) {
  const env = {
    PATH: process.env.PATH, HOME: join(dir, 'home'), TMPDIR: dir,
    XDG_STATE_HOME: join(dir, 'state'), M8_SCRIPTED_KEY: scriptedKey,
    GIT_CONFIG_NOSYSTEM: '1', GIT_CONFIG_GLOBAL: '/dev/null',
    GIT_AUTHOR_NAME: 'M8 Fixture', GIT_AUTHOR_EMAIL: 'fixture@example.invalid',
    GIT_AUTHOR_DATE: '2000-01-01T00:00:00Z',
    GIT_COMMITTER_NAME: 'M8 Fixture', GIT_COMMITTER_EMAIL: 'fixture@example.invalid',
    GIT_COMMITTER_DATE: '2000-01-01T00:00:00Z',
  };
  const fixture = prepare(slot.id, dir, env);
  const { workspace, edits, grade } = fixture;
  const git = (...args) => checked(run('git', args, env, workspace));
  Object.assign(record, { startingRevision: fixture.startingRevision, fixtureVersion: fixture.fixtureVersion,
    toolchain: fixture.versions ?? { node: process.version } });
  const baseline = grade();
  assert.equal(baseline.status, 1);
  assert.match(baseline.stderr, fixture.rejected);
  for (const [file, text] of Object.entries(edits)) writeFileSync(join(workspace, file), text);
  assert.equal(verdict(fixture), 'oracle_pass');
  record.calibration = { baseline: 'rejected', reference: 'accepted' };
  git('restore', '--', ...Object.keys(edits));
  assert.equal(git('status', '--porcelain'), '');

  const metadata = join(workspace, '.git');
  const held = join(dirname(workspace), 'held-git');
  if (slot.profile === 'plain') renameSync(metadata, held);
  let result;
  try {
    result = await script(fixture, slot, dir, env);
  } finally {
    if (slot.profile === 'plain' && !existsSync(metadata)) renameSync(held, metadata);
  }
  Object.assign(record, result);
  if (result.outcome) return result.outcome;
  if (existsSync(held) || git('rev-parse', 'HEAD') !== record.startingRevision ||
      git('diff', '--cached', '--name-only') || git('diff', '--summary')) return 'wrong_result';
  if (slot.id !== 'TS-01') {
    const allowed = Object.keys(edits).sort().map((file) => ` M ${file}\n`).join('');
    const status = run('git', ['status', '--porcelain', '--untracked-files=all', '--ignored'], env, workspace);
    if (status.status !== 0 || status.stdout !== allowed) return 'wrong_result';
  }
  return verdict(fixture);
}

let slot;
while ((slot = smoke.claimNext())) {
  const dir = join(evidence, slot.id);
  mkdirSync(dir, { mode: 0o700 });
  const started = performance.now();
  const record = { ...slot, buildSha256, route: 'scripted', model: 'offline-smoke', usage: 'unknown', cost: 'not_applicable' };
  try {
    record.outcome = await attempt(slot, dir, record);
  } catch (error) {
    record.outcome = 'invalid_fixture';
    record.error = error.message;
  }
  record.elapsedMs = Math.round(performance.now() - started);
  writeFileSync(join(dir, 'attempt.json'), JSON.stringify(record) + '\n', { flag: 'wx', mode: 0o600 });
  if (record.outcome === 'interrupted') break;
  smoke.finish(slot.id, record.outcome);
}
const summary = smoke.summary();
console.log(JSON.stringify(summary));
if (summary.oracle_pass !== cases.length) process.exitCode = 1;
