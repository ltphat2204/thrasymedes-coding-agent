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

test('qualifies the versioned public fixture routes through approved edits', integration, (t) => {
  const evidence = mkdtempSync(join(tmpdir(), 'thras-matched-fixtures-'));
  t.after(() => rmSync(evidence, { recursive: true, force: true }));
  const summary = JSON.parse(execFileSync(process.execPath, [runner, '--matched-fixtures',
    process.env.THRAS_M8_BINARY, process.env.THRAS_TS01_TOOLCHAIN, evidence], { encoding: 'utf8', timeout: 120_000 }));
  assert.equal(summary.oracle_pass, 2);
  for (const [id, edits] of [['BUG-04', 1], ['TS-05', 4]]) {
    const record = JSON.parse(readFileSync(join(evidence, id, 'attempt.json'), 'utf8'));
    assert.equal(record.fixtureVersion, '2');
    assert.equal(record.oracleVersion, '2');
    assert.equal(record.profile, 'git');
    assert.deepEqual(record.calibration, { baseline: 'rejected', reference: 'accepted' });
    assert.equal(record.report.approvals.decisions.approved, edits);
    assert.deepEqual(record.report.edits, { applied: edits, unknown: 0 });
    assert.equal(record.report.oracle, 'pass');
    assert(record.requests <= 6);
    const requests = readFileSync(join(evidence, id, 'model-requests.json'));
    assert.equal(createHash('sha256').update(requests).digest('hex'), record.modelRequestsSha256);
    const [[initial, ...followups]] = JSON.parse(requests);
    assert.equal(followups.length + 1, record.requests);
    const prompt = id === 'BUG-04' ? 'Fix the overlapping pagination boundary.' :
      'Rename the exported ShippingRate interface to DeliveryQuote across the contracts package, app barrel, implementation and caller. Remove the old type name, preserve quote behavior, and leave the ShippingRate audit string untouched.';
    assert.deepEqual(initial.messages.filter(({ role }) => role === 'user').map(({ content }) => content), [prompt]);
    const log = join(evidence, id, 'state', 'thras', 'sessions', record.sessionId, 'session.jsonl');
    const starts = parseJournalPrefix(readFileSync(log, 'utf8'), record.sessionId).filter(({ type }) => type === 'tool.started');
    assert(starts.length <= 12);
    assert(starts.every(({ data }) => ['read_file', 'edit_file'].includes(data.name)));
  }
  const workspace = join(evidence, 'TS-05', 'workspace');
  for (const [file, mutate, diagnostic] of [
    ['packages/app/src/adapter.ts', (text) => text.replaceAll('DeliveryQuote', 'ShippingRate'), /TS2305/],
    ['packages/app/src/index.ts', (text) => text.replace("'ShippingRate'", "'DeliveryQuote'"), /patch scope/],
    ['packages/app/src/index.ts', (text) => text.replace('new FlatRate()', '{ quote: () => 0 }'), /patch scope/],
    ['tsconfig.json', (text) => text + '\n', /patch scope/],
  ]) {
    const target = join(workspace, file);
    const original = readFileSync(target, 'utf8');
    const mutant = mutate(original);
    assert.notEqual(mutant, original);
    writeFileSync(target, mutant);
    try {
      assert.throws(() => execFileSync(process.execPath, [verifier, 'TS-05', workspace, process.env.THRAS_TS01_TOOLCHAIN, '2'],
        { encoding: 'utf8', stdio: ['ignore', 'pipe', 'pipe'], timeout: 30_000 }), (error) => {
        assert.equal(error.status, 1);
        assert.match(error.stderr, /TS-05 verifier: FAIL:/);
        assert.match(error.stderr, diagnostic);
        return true;
      });
    } finally {
      writeFileSync(target, original);
    }
  }
});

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
