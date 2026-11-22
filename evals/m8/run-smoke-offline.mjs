import assert from 'node:assert/strict';
import { spawn, spawnSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { existsSync, lstatSync, mkdirSync, readdirSync, readFileSync, realpathSync, renameSync, writeFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { sourceFile } from '../bug-04/fixture.mjs';
import { checkout, filePaths, rejectOverlap, startingRevision as ts01Revision, toolchain } from '../ts-01/fixture.mjs';
import { openOfflineBatch, openSmoke } from './smoke.mjs';
import { bug05 } from './bug-05-fixture.mjs';
import { oracleVerdict, parseJournalPrefix, reportAttempt } from './attempt-report.mjs';
import { fixtures } from './smoke-fixtures.mjs';
import { tsFixtures } from './typescript-fixtures.mjs';
import { scriptedKey, withScriptedProvider } from './scripted-provider.mjs';

const path = (relative) => fileURLToPath(new URL(relative, import.meta.url));
const sha = (bytes) => createHash('sha256').update(bytes).digest('hex');
const args = process.argv.slice(2);
const bugFixes = args[0] === '--bug-fixes';
const typescript = args[0] === '--typescript';
const developmentSmoke = !bugFixes && !typescript;
const model = bugFixes ? 'offline-bug-fixes' : typescript ? 'offline-typescript' : 'offline-smoke';
if (!developmentSmoke) args.shift();
assert(process.platform === 'darwin' && args.length === (bugFixes ? 2 : 3),
  'usage on macOS: node run-smoke-offline.mjs [--typescript] THRAS_BINARY /absolute/ts01-tools PRIVATE_EVIDENCE or --bug-fixes THRAS_BINARY PRIVATE_EVIDENCE');
const binary = realpathSync(args.shift());
const tools = bugFixes ? undefined : realpathSync(args.shift());
const evidence = realpathSync(args[0]);
rejectOverlap(evidence, checkout);
const buildSha256 = sha(readFileSync(binary));
const bug04 = JSON.parse(readFileSync(path('./bug-04.json'), 'utf8'));
const cases = (bugFixes ? ['BUG-01', 'BUG-02', 'BUG-03', 'BUG-04', 'BUG-05', 'BUG-06']
  : typescript ? ['TS-01', ...Object.keys(tsFixtures)]
    : ['BUG-04', 'TS-01', 'BUG-01', 'BUG-02', 'BUG-03', 'BUG-06']).map((id) => ({
  id, profile: id === 'TS-01' ? 'plain' : 'git',
}));
const scripts = ['./smoke.mjs', './attempt-report.mjs', './smoke-approval.exp', './scripted-provider.mjs',
  '../bug-04/prepare.mjs', '../bug-04/verify.mjs', '../bug-04/fixture.mjs',
  ...(bugFixes ? ['./bug-05-fixture.mjs'] : ['../ts-01/prepare.mjs', '../ts-01/verify.mjs', '../ts-01/fixture.mjs']),
  ...(typescript ? ['./typescript-fixtures.mjs', './typescript-oracle.mjs'] : [])];
const toolInputs = typescript ? ['typescript', 'typescript-language-server'].flatMap((pkg) =>
  filePaths(join(tools, 'node_modules', pkg)).map((file) => `${pkg}/${file}`))
  : ['typescript/bin/tsc', 'typescript/lib/tsc.js', 'typescript/lib/_tsc.js', 'typescript/package.json',
    'typescript-language-server/lib/cli.mjs', 'typescript-language-server/package.json'];
const smoke = (developmentSmoke ? openSmoke : openOfflineBatch)(evidence, cases, { buildSha256, node: process.version, suite: sha(JSON.stringify({
  bug04, ts01Revision, fixtures, runner: sha(readFileSync(path('./run-smoke-offline.mjs'))),
  scripts: scripts.map((file) => sha(readFileSync(path(file)))),
  tools: tools && { path: tools, inputs: toolInputs.map((file) => {
    const entry = join(tools, 'node_modules', file);
    return [file, existsSync(entry) ? sha(readFileSync(entry)) : null];
  }) },
})) });

function report(slotId, observations, editCount) {
  const result = reportAttempt({ slotId, ...observations });
  if (slotId === 'TS-04' && result.outcome === 'oracle_pass' && observations.journal?.some(({ type, data }) =>
    (type === 'tool.started' && data?.name !== 'edit_file') ||
    (type === 'approval.requested' && data?.call?.name !== 'edit_file'))) {
    result.outcome = 'wrong_result';
    result.failureCategory = 'unexpected_tool';
  }
  if (!developmentSmoke && result.outcome === 'oracle_pass' && (result.journal !== 'complete' ||
      result.approvals.requests !== editCount || result.approvals.decisions.approved !== editCount ||
      result.edits.applied !== editCount || result.edits.unknown !== 0 || result.workspace.state !== 'changed')) {
    result.outcome = 'invalid_fixture';
    result.failureCategory = 'missing_attempt_evidence';
  }
  return { ...result, evidenceRef: `${model}:${slotId}` };
}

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

  const ts = tsFixtures[id];
  const { files, edits, prompt, check, startingRevision } = ts ?? (id === 'BUG-05' ? bug05 : fixtures[id]);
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
  if (ts) {
    mkdirSync(env.HOME, { mode: 0o700 });
    const { versions } = toolchain(tools, workspace, env.HOME);
    const rejected = { 'TS-02': /TS2339: Property 'reason'/, 'TS-03': /oracle\.ts.*TS2344/,
      'TS-04': /TS2307: Cannot find module '@stock\/contracts'/, 'TS-05': /TS2305:.*DeliveryQuote/ }[id];
    return { workspace, startingRevision, fixtureVersion: '1', edits, prompt, versions,
      accepted: new RegExp(`^${id} verifier: PASS$`), rejected,
      candidateFailure: new RegExp(`^${id} verifier: FAIL:`),
      grade: () => run(process.execPath, [path('./typescript-oracle.mjs'), id, workspace, tools], env, dir, 50_000) };
  }
  const grader = join(dir, 'grader.mjs');
  writeFileSync(grader, check, { mode: 0o600 });
  return { workspace, startingRevision, fixtureVersion: '1', edits, prompt,
    accepted: /^M8 smoke oracle: PASS$/,
    rejected: id === 'BUG-05' ? /same key must return the original order ID/ : /AssertionError/,
    candidateFailure: /AssertionError/,
    grade: () => node([grader, workspace]) };
}

const sessionIdPattern = /^[a-f0-9]{32}$/;

function sessionEvidence({ workspace }, env, sessionId) {
  const dir = join(env.XDG_STATE_HOME, 'thras', 'sessions');
  try {
    // Each slot has fresh state and only one direct run. A crash can leave
    // durable records before its session ID appears in CLI output.
    if (!sessionIdPattern.test(sessionId)) {
      const sessions = readdirSync(dir).filter((name) => sessionIdPattern.test(name));
      if (sessions.length !== 1) return {};
      [sessionId] = sessions;
    }
    const log = join(dir, sessionId, 'session.jsonl');
    const info = lstatSync(log);
    if (!info.isFile() || info.nlink !== 1 || info.uid !== process.getuid() || (info.mode & 0o077)) return {};
    const journal = parseJournalPrefix(readFileSync(log, 'utf8'), sessionId);
    if (!journal) return {};
    let checkpoints;
    try {
      const result = run(binary, ['checkpoint', 'list', '--session', sessionId], env, workspace, 5_000);
      const value = result.status === 0 ? JSON.parse(result.stdout) : null;
      if (Array.isArray(value)) checkpoints = value;
    } catch {
      // A valid case can still be reviewed from durable task/tool events.
    }
    return { journal, checkpoints, sessionId };
  } catch {
    return {};
  }
}

function observeWorkspace(slot, { workspace, startingRevision, edits }, held, env) {
  const git = (...args) => run('git', args, env, workspace);
  const statusArgs = ['status', '--porcelain', '-z', '--untracked-files=all'];
  if (slot.id !== 'TS-01') statusArgs.push('--ignored'); // TS-01 also has setup dependencies.
  const [head, staged, modes, status] = [git('rev-parse', 'HEAD'), git('diff', '--cached', '--name-only'),
    git('diff', '--summary'), git(...statusArgs)];
  if ([head, staged, modes, status].some((result) => result.status !== 0)) return {};
  const allowed = new Set(Object.keys(edits).map((file) => ` M ${file}`));
  const metadataChanged = existsSync(held) || head.stdout.trim() !== startingRevision || Boolean(staged.stdout || modes.stdout);
  return {
    state: metadataChanged || status.stdout ? 'changed' : 'unchanged',
    scope: metadataChanged || status.stdout.split('\0').filter(Boolean).some((entry) => !allowed.has(entry))
      ? 'outside_scope' : 'within_scope',
  };
}

async function script(fixture, slot, dir, env) {
  const { workspace, edits, prompt } = fixture;
  const calls = Object.entries(edits).map(([path, content]) => ['edit_file', { path, content }]);
  return withScriptedProvider(env.HOME, model, calls, 'Scripted offline attempt ended.', async (observed) => {
    const output = join(dir, 'cli.jsonl');
    const cli = spawn('/usr/bin/expect', [path('./smoke-approval.exp'), String(Math.ceil(slot.timeoutMs / 1000)),
      String(calls.length), join(dir, 'terminal.log'), output,
      binary, 'run', '--endpoint', 'scripted', '--model', model, '--workflow', 'direct', '--output', 'jsonl', prompt],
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
    const trace = existsSync(output) ? readFileSync(output) : Buffer.alloc(0);
    const result = { requests, cliSha256: sha(trace) };
    try {
      result.cli = trace.toString().trim().split('\n').filter(Boolean).map(JSON.parse);
      if (!result.cli.every((event) => typeof event?.type === 'string')) delete result.cli;
    } catch {
      // The private journal may still have usable events.
    }
    const events = result.cli ?? [];
    result.sessionId = events.at(-1)?.session_id;
    if (status === 'interrupted') result.execution = 'interrupted';
    else if (status === 124) result.execution = 'timeout';
    else if (observed.rejected || events.some(({ type, data }) => type === 'task.finished' &&
      data?.status === 'failed' && /^(custom endpoint|provider)/i.test(data.error ?? ''))) {
      result.execution = 'provider_failure';
    } else {
      const approvals = events.filter(({ type }) => type === 'approval.decided');
      if (status !== 0 || requests !== calls.length + 1 || events.at(-1)?.type !== 'task.finished' ||
          events.at(-1).data?.status !== 'completed' || approvals.length !== calls.length ||
          !approvals.every(({ data }) => data?.decision === 'approved')) result.execution = 'wrong_result';
    }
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
  if (Object.keys(edits).length) {
    assert.equal(oracleVerdict(fixture, baseline), 'fail', baseline.stderr || baseline.stdout);
    assert.match(baseline.stderr, fixture.rejected);
    for (const [file, text] of Object.entries(edits)) writeFileSync(join(workspace, file), text);
    const reference = grade();
    assert.equal(oracleVerdict(fixture, reference), 'pass', reference.stderr || reference.stdout);
    record.calibration = { baseline: 'rejected', reference: 'accepted' };
    git('restore', '--', ...Object.keys(edits));
  } else {
    assert.equal(oracleVerdict(fixture, baseline), 'pass');
    record.calibration = { baseline: 'accepted', reference: 'not_applicable' };
  }
  assert.equal(git('status', '--porcelain'), '');

  const metadata = join(workspace, '.git');
  const held = join(dirname(workspace), 'held-git');
  if (slot.profile === 'plain') renameSync(metadata, held);
  let cli, execution, evidence;
  try {
    const result = await script(fixture, slot, dir, env);
    ({ cli, execution } = result);
    evidence = sessionEvidence(fixture, env, result.sessionId);
    Object.assign(record, { requests: result.requests, cliSha256: result.cliSha256, sessionId: evidence.sessionId });
  } finally {
    if (slot.profile === 'plain' && !existsSync(metadata)) renameSync(held, metadata);
  }
  let observed, oracle;
  try {
    observed = observeWorkspace(slot, fixture, held, env);
    if (!developmentSmoke) {
      const patch = run('git', ['diff', '--no-ext-diff', '--binary', fixture.startingRevision, '--'], env, workspace);
      assert.equal(patch.status, 0, 'could not retain tracked patch');
      writeFileSync(join(dir, 'candidate.patch'), patch.stdout, { flag: 'wx', mode: 0o600 });
      record.patchSha256 = sha(patch.stdout);
    }
  } catch (error) {
    record.workspaceError = error.message;
    if (!developmentSmoke) observed = undefined;
  }
  // Do not compile or execute TypeScript from a workspace that failed its scope check.
  if (typescript && observed?.scope !== 'within_scope') {
    return report(slot.id, { cli, execution, ...evidence, workspace: observed, oracle: 'missing' });
  }
  try {
    const { status, stdout, stderr } = grade();
    record.oracleEvidence = { status, stdout, stderr }; // Remains in the owner-only attempt record.
    oracle = oracleVerdict(fixture, record.oracleEvidence);
    if (oracle === 'invalid') record.error = 'the oracle did not report a pass or a recognized rejection';
  } catch (error) {
    oracle = 'invalid';
    record.error = error.message;
  }
  return report(slot.id, { cli, execution, ...evidence, workspace: observed, oracle }, Object.keys(edits).length);
}

let slot;
while ((slot = smoke.claimNext())) {
  const dir = join(evidence, slot.id);
  mkdirSync(dir, { mode: 0o700 });
  const started = performance.now();
  const record = { ...slot, buildSha256, route: 'scripted', model, usage: 'unknown', cost: 'not_applicable' };
  try {
    record.report = await attempt(slot, dir, record);
  } catch (error) {
    record.report = report(slot.id, { execution: 'invalid_fixture' });
    record.error = error.message;
  }
  record.outcome = record.report.outcome;
  record.elapsedMs = Math.round(performance.now() - started);
  const pending = join(dir, 'attempt.pending');
  writeFileSync(pending, JSON.stringify(record) + '\n', { flag: 'wx', mode: 0o600 });
  renameSync(pending, join(dir, 'attempt.json'));
  if (record.outcome === 'interrupted') break;
  smoke.finish(slot.id, record.outcome);
}
const summary = smoke.summary();
const attempts = smoke.startedIDs().map((id) => {
  const file = join(evidence, id, 'attempt.json');
  return existsSync(file) ? JSON.parse(readFileSync(file, 'utf8')).report
    : report(id, { execution: 'interrupted' });
});
console.log(JSON.stringify({ ...summary, attempts }));
if (summary.oracle_pass !== cases.length) process.exitCode = 1;
