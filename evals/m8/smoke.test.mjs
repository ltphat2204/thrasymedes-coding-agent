import assert from 'node:assert/strict';
import { execFileSync, spawn } from 'node:child_process';
import { once } from 'node:events';
import { chmodSync, existsSync, mkdirSync, mkdtempSync, readFileSync, renameSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';
import { setTimeout as delay } from 'node:timers/promises';
import { openSmoke } from './smoke.mjs';

const cases = ['BUG-04', 'TS-01', 'BUG-01', 'REF-01', 'NODE-03', 'FLOW-01']
  .map((id) => ({ id, profile: 'git' }));
cases[1] = { id: 'TS-01', profile: 'plain', timeoutMs: 720_000 };

function directory(t) {
  const path = mkdtempSync(join(tmpdir(), 'thras-smoke-test-'));
  t.after(() => rmSync(path, { recursive: true, force: true }));
  return path;
}

test('reopens the frozen batch without replacing started attempts', (t) => {
  const path = directory(t);
  const first = openSmoke(path, cases);
  const interrupted = first.claimNext();
  assert.equal(interrupted.id, 'BUG-04');
  assert.equal(interrupted.timeoutMs, 600_000);
  const resumed = openSmoke(path, cases);
  const ts = resumed.claimNext();
  assert.equal(ts.id, 'TS-01');
  assert.equal(ts.timeoutMs, 720_000);
  resumed.finish(ts.id, 'provider_failure');
  for (const outcome of ['timeout', 'wrong_result', 'invalid_fixture', 'oracle_pass']) {
    resumed.finish(resumed.claimNext().id, outcome);
  }
  assert.equal(resumed.claimNext(), null);
  assert.deepEqual(resumed.summary(), {
    started: 6, neverStarted: 0, interrupted: 1,
    provider_failure: 1, timeout: 1, wrong_result: 1, invalid_fixture: 1, oracle_pass: 1,
  });
  assert.throws(() => resumed.finish(ts.id, 'oracle_pass'), /already finished/);
});

test('refuses schedule drift and a seventh attempt', (t) => {
  const path = directory(t);
  openSmoke(path, cases);
  assert.throws(() => openSmoke(path, [...cases].reverse()), /frozen/);
  assert.throws(() => openSmoke(path, [...cases, { id: 'BUG-02', profile: 'git' }]), /six/);
});

test('an interrupted worker leaves its slot reserved after process exit', async (t) => {
  const path = directory(t);
  const moduleURL = new URL('./smoke.mjs', import.meta.url).href;
  const child = spawn(process.execPath, ['--input-type=module', '-e',
    `import { openSmoke } from ${JSON.stringify(moduleURL)};
     console.log(openSmoke(process.argv[1], JSON.parse(process.argv[2])).claimNext().id);
     setInterval(() => {}, 1000);`,
    path, JSON.stringify(cases)]);
  t.after(() => child.kill());
  const exited = once(child, 'exit');
  const [message] = await once(child.stdout, 'data');
  assert.equal(message.toString().trim(), 'BUG-04');
  child.kill('SIGTERM');
  assert.deepEqual(await exited, [null, 'SIGTERM']);
  const resumed = openSmoke(path, cases);
  assert.equal(resumed.claimNext().id, 'TS-01');
  assert.equal(resumed.summary().interrupted, 2);
});

test('calibrates and grades six offline attempts through the production CLI without replay', {
  skip: !process.env.THRAS_M8_BINARY || !process.env.THRAS_TS01_TOOLCHAIN,
}, (t) => {
  const path = directory(t);
  const args = [fileURLToPath(new URL('./run-smoke-offline.mjs', import.meta.url)),
    process.env.THRAS_M8_BINARY, process.env.THRAS_TS01_TOOLCHAIN, path];
  const run = () => JSON.parse(execFileSync(process.execPath, args, { encoding: 'utf8', timeout: 120_000 }));
  const first = run();
  assert.equal(first.oracle_pass, 6);
  assert.equal(first.started, 6);
  assert.equal(first.neverStarted, 0);
  const records = ['BUG-04', 'TS-01', 'BUG-01', 'BUG-02', 'BUG-03', 'BUG-06']
    .map((id) => join(path, id, 'attempt.json'));
  const before = records.map((file) => readFileSync(file, 'utf8'));
  for (const [i, text] of before.entries()) {
    const record = JSON.parse(text);
    assert.deepEqual(record.calibration, { baseline: 'rejected', reference: 'accepted' });
    assert.equal(record.outcome, 'oracle_pass');
    assert.match(record.startingRevision, /^[a-f0-9]{40}$/);
    const count = record.id === 'TS-01' ? 3 : 1;
    const report = first.attempts[i];
    assert.deepEqual(report, record.report);
    assert.equal(report.turnStatus, 'completed');
    assert.equal(report.approvals.requests, count);
    assert.equal(report.approvals.decisions.approved, count);
    assert.deepEqual(report.edits, { applied: count, unknown: 0 });
    assert.deepEqual(report.workspace, { state: 'changed', scope: 'within_scope' });
    assert.equal(report.oracle, 'pass');
    assert.equal(report.evidenceRef, `offline-smoke:${record.id}`);
    assert.equal(report.failureCategory, null);
    assert.equal(record.oracleEvidence.status, 0);
    assert.ok(record.oracleEvidence.stdout.trim());
    assert.ok(!JSON.stringify(report).includes(record.oracleEvidence.stdout.trim()));
  }
  assert.deepEqual(run(), first);
  assert.deepEqual(records.map((file) => readFileSync(file, 'utf8')), before);
});

test('the offline approval driver enforces a wall-clock timeout', { skip: process.platform !== 'darwin' }, (t) => {
  const path = directory(t);
  const driver = fileURLToPath(new URL('./smoke-approval.exp', import.meta.url));
  assert.throws(() => execFileSync('/usr/bin/expect', [driver, '1', '1', join(path, 'terminal'),
    join(path, 'output'), '/bin/sleep', '20'], { timeout: 5000 }), { status: 124 });
});

test('an interrupted batch resumes without replay and records outcomes separately', {
  skip: !process.env.THRAS_M8_BINARY || !process.env.THRAS_TS01_TOOLCHAIN,
}, async (t) => {
  const path = directory(t);
  const proof = join(path, 'evidence');
  const bin = join(path, 'thras');
  const marker = join(path, 'first-cli-started');
  const badTools = join(path, 'missing-toolchain');
  mkdirSync(badTools);
  const shell = (str) => `'${str.replaceAll("'", "'\\''")}'`;
  const runner = fileURLToPath(new URL('./run-smoke-offline.mjs', import.meta.url));
  writeFileSync(bin, `#!/bin/sh
if [ ! -f ${shell(marker)} ]; then
  : > ${shell(marker)}
  exec /bin/sleep 120
fi
if [ "$1" != run ]; then
  exec ${shell(process.env.THRAS_M8_BINARY)} "$@"
fi
case "\${TMPDIR##*/}" in
  BUG-01)
    endpoint=$(/usr/bin/awk -F 'base_url: |/v1' '/base_url:/ { print $2 }' "$HOME/.config/thras/config.yaml")
    /usr/bin/curl -s --max-time 3 -X POST "$endpoint/v1/chat/completions"
    exit 1 ;;
  BUG-02) exit 124 ;;
  BUG-03) exit 0 ;;
  BUG-06)
    ${shell(process.env.THRAS_M8_BINARY)} "$@" || exit $?
    printf 'process.exit(0);\\n' > src/quantity.mjs
    exit 0 ;;
esac
exec ${shell(process.env.THRAS_M8_BINARY)} "$@"
`, { mode: 0o700 });
  mkdirSync(proof, { mode: 0o700 });
  const args = [runner, bin, badTools, proof];
  const child = spawn(process.execPath, args, { stdio: ['ignore', 'pipe', 'inherit'] });
  t.after(() => child.kill());
  const ended = once(child, 'close');
  let stdout = '';
  child.stdout.setEncoding('utf8').on('data', (chunk) => { stdout += chunk; });
  for (let count = 0; count < 200 && !existsSync(marker); count++) await delay(25);
  assert(existsSync(marker), 'the CLI did not start');
  child.kill('SIGTERM');
  assert.deepEqual(await ended, [1, null]);
  assert.equal(JSON.parse(stdout).interrupted, 1);
  const file = join(proof, 'BUG-04', 'attempt.json');
  const before = readFileSync(file, 'utf8');
  assert.equal(JSON.parse(before).outcome, 'interrupted');
  assert.throws(() => execFileSync(process.execPath, args, { encoding: 'utf8', timeout: 120_000 }), (error) => {
    const { attempts, ...summary } = JSON.parse(error.stdout);
    assert.equal(error.status, 1);
    assert.deepEqual(summary, { started: 6, neverStarted: 0, interrupted: 1,
      provider_failure: 1, timeout: 1, wrong_result: 1, invalid_fixture: 2, oracle_pass: 0 });
    assert.deepEqual(attempts.map(({ failureCategory }) => failureCategory),
      ['interrupted', 'fixture_error', 'provider_failure', 'timeout', 'turn_incomplete', 'oracle_invalid']);
    assert.equal(attempts[0].oracle, 'fail');
    assert.deepEqual(attempts[0].edits, { applied: null, unknown: null });
    assert.equal(attempts.at(-1).turnStatus, 'completed');
    assert.equal(attempts.at(-1).oracle, 'invalid');
    assert.deepEqual(attempts.at(-1).edits, { applied: 1, unknown: 0 });
    return true;
  });
  assert.equal(readFileSync(file, 'utf8'), before);
  const falsePass = JSON.parse(readFileSync(join(proof, 'BUG-06', 'attempt.json'), 'utf8'));
  assert.equal(falsePass.outcome, 'invalid_fixture');
  assert.match(falsePass.error, /oracle did not report a pass/);

  // Simulate a hard stop after the slot claim but before publishing its receipt.
  renameSync(file, join(proof, 'BUG-04', 'attempt.pending'));
  assert.throws(() => execFileSync(process.execPath, args, { encoding: 'utf8', timeout: 120_000 }), (error) => {
    const { attempts, interrupted } = JSON.parse(error.stdout);
    assert.equal(error.status, 1);
    assert.equal(interrupted, 1);
    assert.equal(attempts[0].failureCategory, 'interrupted');
    assert.equal(attempts[0].evidenceRef, 'offline-smoke:BUG-04');
    assert.deepEqual(attempts[0].edits, { applied: null, unknown: null });
    return true;
  });
  assert(!existsSync(file), 'a claimed slot must not be replayed');
});

test('refuses a shared evidence directory before trusting its records', (t) => {
  const path = directory(t);
  chmodSync(path, 0o770);
  assert.throws(() => openSmoke(path, cases), /must be private/);
});
