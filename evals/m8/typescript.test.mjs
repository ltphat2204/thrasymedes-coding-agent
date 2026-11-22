import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { appendFileSync, cpSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';
import { versions } from '../ts-01/fixture.mjs';
import { parseJournalPrefix } from './attempt-report.mjs';

const runner = fileURLToPath(new URL('./run-smoke-offline.mjs', import.meta.url));
const verifier = fileURLToPath(new URL('./typescript-oracle.mjs', import.meta.url));
const ids = ['TS-01', 'TS-02', 'TS-03', 'TS-04', 'TS-05'];
const integration = { skip: process.platform !== 'darwin' ||
  !process.env.THRAS_M8_BINARY || !process.env.THRAS_TS01_TOOLCHAIN };

test('calibrates the five TypeScript cases and independently grades the approved CLI edits', integration, (t) => {
  const dir = mkdtempSync(join(tmpdir(), 'thras-offline-typescript-'));
  t.after(() => rmSync(dir, { recursive: true, force: true }));
  const tools = join(dir, 'toolchain');
  const evidence = join(dir, 'evidence');
  mkdirSync(evidence, { mode: 0o700 });
  cpSync(process.env.THRAS_TS01_TOOLCHAIN, tools, { recursive: true, verbatimSymlinks: true });
  const args = [runner, '--typescript', process.env.THRAS_M8_BINARY, tools, evidence];
  const run = (options = {}) => JSON.parse(execFileSync(process.execPath, args,
    { encoding: 'utf8', timeout: 120_000, ...options }));
  const summary = run();
  assert.equal(summary.started, 5);
  assert.equal(summary.oracle_pass, 5);
  assert.deepEqual(summary.attempts.map(({ evidenceRef }) => evidenceRef), ids.map((id) => `offline-typescript:${id}`));
  for (const [i, id] of ids.entries()) {
    const record = JSON.parse(readFileSync(join(evidence, id, 'attempt.json'), 'utf8'));
    assert.match(record.startingRevision, /^[a-f0-9]{40}$/);
    assert.equal(record.fixtureVersion, id === 'TS-04' ? '2' : '1');
    assert.deepEqual(record.calibration, { baseline: 'rejected', reference: 'accepted' });
    assert.equal(record.profile, id === 'TS-01' ? 'plain' : 'git');
    assert.deepEqual(record.toolchain, versions);
    assert.equal(record.oracleEvidence.status, 0);
    assert.match(record.oracleEvidence.stdout, new RegExp(`${id} verifier: PASS`));
    const patch = readFileSync(join(evidence, id, 'candidate.patch'));
    assert.match(patch.toString(), /^diff --git /);
    assert.equal(createHash('sha256').update(patch).digest('hex'), record.patchSha256);
    const { approvals, edits, workspace, oracle } = summary.attempts[i];
    const count = { 'TS-01': 3, 'TS-05': 4 }[id] ?? 1;
    assert.equal(approvals.decisions.approved, count);
    assert.deepEqual(edits, { applied: count, unknown: 0 });
    assert.deepEqual(workspace, { state: 'changed', scope: 'within_scope' });
    assert.equal(oracle, 'pass');
    if (id === 'TS-04') {
      const log = join(evidence, id, 'state', 'thras', 'sessions', record.sessionId, 'session.jsonl');
      const events = parseJournalPrefix(readFileSync(log, 'utf8'), record.sessionId);
      assert(events);
      assert.deepEqual(events.filter(({ type }) => type === 'tool.started').map(({ data }) => data.name),
        ['read_file', 'edit_file']);
    }
  }
  assert.deepEqual(run(), summary, 'resuming a frozen batch does not replace its receipts');

  for (const [id, change, diagnostic] of [
    ['TS-03', (source) => source.replace('select: (row: T) => R)', 'select: (row: T) => R, extra?: number)'), /TS2344/],
    ['TS-05', (source) => source + '\nexport type ShippingRate = DeliveryQuote;\n', /TS2578/],
  ]) {
    const workspace = join(dir, `${id}-mutation`);
    cpSync(join(evidence, id, 'workspace'), workspace, { recursive: true });
    const file = join(workspace, 'packages/contracts/src/index.ts');
    const source = readFileSync(file, 'utf8');
    const mutant = change(source);
    assert.notEqual(mutant, source);
    writeFileSync(file, mutant);
    assert.throws(() => execFileSync(process.execPath, [verifier, id, workspace, tools],
      { encoding: 'utf8', stdio: ['ignore', 'pipe', 'pipe'], timeout: 30_000 }), (error) => {
      assert.equal(error.status, 1);
      assert.match(error.stderr, new RegExp(`${id} verifier: FAIL`));
      assert.match(error.stderr, diagnostic);
      return true;
    });
  }

  appendFileSync(join(tools, 'node_modules/typescript/lib/lib.es5.d.ts'), '\n// changed standard library input\n');
  assert.throws(() => run({ stdio: ['ignore', 'pipe', 'pipe'] }), (error) => {
    assert.equal(error.status, 1);
    assert.match(error.stderr, /schedule differs from the frozen schedule/);
    return true;
  });
});
