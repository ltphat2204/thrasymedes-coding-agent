import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { once } from 'node:events';
import { chmodSync, mkdtempSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { test } from 'node:test';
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

test('refuses a shared evidence directory before trusting its records', (t) => {
  const path = directory(t);
  chmodSync(path, 0o770);
  assert.throws(() => openSmoke(path, cases), /must be private/);
});
