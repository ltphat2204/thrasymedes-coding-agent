import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { mkdirSync, mkdtempSync, readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';

const ids = ['BUG-01', 'BUG-02', 'BUG-03', 'BUG-04', 'BUG-05', 'BUG-06'];
const runner = fileURLToPath(new URL('./run-smoke-offline.mjs', import.meta.url));
const integration = { skip: process.platform !== 'darwin' || !process.env.THRAS_M8_BINARY };

function temporary(t) {
  const dir = mkdtempSync(join(tmpdir(), 'thras-offline-bug-fixes-'));
  t.after(() => rmSync(dir, { recursive: true, force: true }));
  return dir;
}

const args = (binary, evidence) => [runner, '--bug-fixes', binary, evidence];

test('calibrates and independently grades every bug fix through the production CLI offline', integration, (t) => {
  const dir = temporary(t);
  const run = () => JSON.parse(execFileSync(process.execPath, args(process.env.THRAS_M8_BINARY, dir),
    { encoding: 'utf8', timeout: 120_000 }));
  const summary = run();
  assert.equal(summary.started, ids.length);
  assert.equal(summary.oracle_pass, ids.length);
  assert.deepEqual(summary.attempts.map((report) => report.evidenceRef), ids.map((id) => `offline-bug-fixes:${id}`));
  for (const id of ids) {
    const record = JSON.parse(readFileSync(join(dir, id, 'attempt.json'), 'utf8'));
    assert.match(record.startingRevision, /^[a-f0-9]{40}$/);
    assert.equal(record.profile, 'git');
    assert.equal(record.route, 'scripted');
    assert.equal(record.model, 'offline-bug-fixes');
    assert.deepEqual(record.calibration, { baseline: 'rejected', reference: 'accepted' });
    assert.equal(record.toolchain.node, process.version);
    assert.equal(record.report.turnStatus, 'completed');
    assert.equal(record.report.approvals.requests, 1);
    assert.equal(record.report.approvals.decisions.approved, 1);
    assert.deepEqual(record.report.edits, { applied: 1, unknown: 0 });
    assert.deepEqual(record.report.workspace, { state: 'changed', scope: 'within_scope' });
    assert.equal(record.report.oracle, 'pass');
    const patch = readFileSync(join(dir, id, 'candidate.patch'));
    assert.match(patch.toString(), /^diff --git /);
    assert.equal(createHash('sha256').update(patch).digest('hex'), record.patchSha256);
  }
  const orderWorkspace = join(dir, 'BUG-05', 'workspace');
  assert.deepEqual(readdirSync(orderWorkspace).sort(), ['.git', 'sql', 'src']);
  assert.deepEqual(readdirSync(join(orderWorkspace, 'sql')), ['schema.sql']);
  assert.deepEqual(readdirSync(join(orderWorkspace, 'src')), ['create-order.mjs']);
  assert.deepEqual(run(), summary, 'reattaching to a finished batch must not replay a slot');
});

test('rejects a retry that still writes and separates passing grading from missing edit evidence', integration, (t) => {
  const dir = temporary(t);
  const evidence = join(dir, 'evidence');
  const binary = join(dir, 'thras');
  const mutate = join(dir, 'mutate.mjs');
  mkdirSync(evidence, { mode: 0o700 });
  const quote = (str) => `'${str.replaceAll("'", "'\\''")}'`;
  writeFileSync(mutate, `import assert from 'node:assert/strict';
import { readFileSync, writeFileSync } from 'node:fs';
const file = 'src/create-order.mjs';
const before = readFileSync(file, 'utf8');
const after = before.replace('  const order =', "  db.prepare('UPDATE orders SET quantity = quantity WHERE request_key = ?').run(key);\\n  const order =");
assert.notEqual(before, after);
writeFileSync(file, after);
`);
  writeFileSync(binary, `#!/bin/sh
${quote(process.env.THRAS_M8_BINARY)} "$@" || exit $?
[ "$1" = run ] || exit 0
case "\${TMPDIR##*/}" in
  BUG-05) ${quote(process.execPath)} ${quote(mutate)} ;;
  BUG-06) /bin/rm "$XDG_STATE_HOME"/thras/sessions/*/session.jsonl ;;
esac
`, { mode: 0o700 });
  assert.throws(() => execFileSync(process.execPath, args(binary, evidence), { encoding: 'utf8', timeout: 120_000 }), (error) => {
    assert.equal(error.status, 1);
    const { oracle_pass, attempts } = JSON.parse(error.stdout);
    assert.equal(oracle_pass, 4);
    const retry = attempts.find((r) => r.evidenceRef === 'offline-bug-fixes:BUG-05');
    assert.equal(retry.oracle, 'fail');
    assert.equal(retry.failureCategory, 'oracle_rejected');
    const missing = attempts.find((r) => r.evidenceRef === 'offline-bug-fixes:BUG-06');
    assert.equal(missing.turnStatus, 'completed');
    assert.equal(missing.oracle, 'pass');
    assert.deepEqual(missing.edits, { applied: null, unknown: null });
    assert.equal(missing.outcome, 'invalid_fixture');
    assert.equal(missing.failureCategory, 'missing_attempt_evidence');
    return true;
  });
});
