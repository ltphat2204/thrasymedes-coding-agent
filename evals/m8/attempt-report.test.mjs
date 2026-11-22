import assert from 'node:assert/strict';
import { test } from 'node:test';
import { oracleVerdict, parseJournalPrefix, reportAttempt } from './attempt-report.mjs';

const owner = 'a'.repeat(32);
const id = (seq) => `${owner}:${seq}`;
const event = (seq, type, data = {}, parent) => ({
  seq, id: id(seq), type, data, parent: parent && id(parent), session_id: owner, schema_version: 1,
});
const session = [event(1, 'session.started'), event(2, 'task.started')];
const turn = (seq) => event(seq, 'task.finished', { status: 'completed', text: 'SECRET model output' });
const workspace = (state) => ({ state, scope: 'within_scope', filenames: ['secret-name.js'] });
const fixture = { accepted: /^oracle: PASS$/, candidateFailure: /^oracle: REJECTED$/ };
const report = (observations) => reportAttempt({ slotId: 'BUG-04', ...observations });

test('the oracle, not completion or change count, distinguishes no-edit failure from valid no-change', () => {
  const observations = { journal: [...session, turn(3)], checkpoints: [], workspace: workspace('unchanged') };
  const rejected = report({ ...observations, oracle: oracleVerdict(fixture, { status: 1, stderr: 'oracle: REJECTED' }) });
  assert.equal(rejected.turnStatus, 'completed');
  assert.deepEqual(rejected.workspace, { state: 'unchanged', scope: 'within_scope' });
  assert.deepEqual(rejected.edits, { applied: 0, unknown: 0 });
  assert.equal(rejected.approvals.requests, 0);
  assert.equal(rejected.oracle, 'fail');
  assert.equal(rejected.failureCategory, 'oracle_rejected');
  assert.equal(rejected.outcome, 'wrong_result');

  const accepted = report({ ...observations, oracle: oracleVerdict(fixture, { status: 0, stdout: 'oracle: PASS\n' }) });
  assert.equal(accepted.outcome, 'oracle_pass');
  assert.equal(accepted.failureCategory, null);
  assert.deepEqual(accepted.edits, rejected.edits);
});

test('missing or invalid grading cannot pass, even when repair bytes are present', () => {
  const base = { journal: [...session, turn(3)], workspace: workspace('changed') };
  for (const [verdict, detail] of [[oracleVerdict(fixture), 'missing'],
    [oracleVerdict(fixture, { status: 0, stdout: 'SECRET not a verdict' }), 'invalid'],
    [oracleVerdict(fixture, { status: 1, stderr: 'SECRET verifier crashed' }), 'invalid']]) {
    const result = report({ ...base, oracle: verdict });
    assert.equal(result.oracle, detail);
    assert.equal(result.failureCategory, `oracle_${detail}`);
    assert.equal(result.outcome, 'invalid_fixture');
  }
});

test('an unsafe patch can fail scope without executing the oracle', () => {
  const result = report({ journal: [...session, turn(3)], oracle: 'missing',
    workspace: { state: 'changed', scope: 'outside_scope' } });
  assert.equal(result.oracle, 'missing');
  assert.equal(result.outcome, 'wrong_result');
  assert.equal(result.failureCategory, 'workspace_out_of_scope');
});

const call = { id: 'nested-1', name: 'edit_file', arguments: '{"path":"secret-name.js","content":"SECRET"}' };
const message = (result, callId = call.id) => ({ role: 'tool', call_id: callId, result });
const approval = { call, title: 'SECRET preview' };
const nested = [event(3, 'code.call', call), event(4, 'code.approval.requested', approval, 3),
  event(5, 'code.approval.decided', { decision: 'approved' }, 4), event(6, 'code.tool.started', call, 5),
  event(7, 'workspace.edit.intent', { Path: 'secret-name.js' }, 6)];
const receipt = { code: { completed_edits: [1], unknown_calls: [1] }, content: 'SECRET script receipt' };

test('only complete, ordered records in a journal prefix count as durable', () => {
  const text = [...session, ...nested].map((event) => JSON.stringify(event)).join('\n') + '\n';
  const journal = parseJournalPrefix(text + '{"type":"code.tool.completed"', owner);
  assert.deepEqual(report({ journal }).edits, { applied: 0, unknown: 1 });
  assert.equal(parseJournalPrefix(text + '{bad}\n', owner), undefined);
  assert.equal(parseJournalPrefix(text + JSON.stringify(turn(6)) + '\n', owner), undefined);
  assert.equal(report({ journal: parseJournalPrefix(text + JSON.stringify(turn(9)) + '\n', owner) }).turnStatus, 'completed');
});

test('an invalid verdict is not a rejection even when a turn or script failed', () => {
  const result = report({ execution: 'wrong_result', oracle: 'invalid', workspace: workspace('unchanged') });
  assert.equal(result.outcome, 'invalid_fixture');
  assert.equal(result.failureCategory, 'oracle_invalid');
  assert.equal(result.turnStatus, 'unknown');
});

test('uses nested starts and checkpoints once and excludes denials, no-ops and script receipts', () => {
  const journal = [...session, ...nested, event(8, 'code.tool.completed', message({ content: 'approved edit applied' }), 6),
    event(9, 'code.finished', receipt), event(10, 'tool.completed', message(receipt, 'script')),
    event(11, 'approval.requested', approval), event(12, 'approval.decided', { decision: 'denied' }, 11),
    event(13, 'tool.completed', message({ error: 'action denied' }), 12),
    event(14, 'tool.completed', message({ content: 'file already has the requested content; no edit applied' })), turn(15)];
  const checkpoints = [{ id: id(7), path: 'secret-name.js', status: 'completed' }];
  for (const evidence of [checkpoints, undefined]) {
    const result = report({ journal, checkpoints: evidence, workspace: workspace('changed'), oracle: 'pass' });
    assert.equal(result.turnStatus, 'completed');
    assert.equal(result.outcome, 'oracle_pass');
    assert.deepEqual(result.approvals, { requests: 2, decisions: { approved: 1, denied: 1, unavailable: 0, cancelled: 0 }, pending: 0 });
    assert.deepEqual(result.edits, { applied: 1, unknown: 0 });
    assert.doesNotMatch(JSON.stringify(result), /secret-name|SECRET|nested-1/);
  }
  const deniedOrNoop = report({ journal: [...session, ...journal.slice(10)], checkpoints: [], workspace: workspace('unchanged'), oracle: 'pass' });
  assert.deepEqual(deniedOrNoop.edits, { applied: 0, unknown: 0 });
});

test('a completed checkpoint is reused without relying on human-readable success text', () => {
  const journal = [...session, ...nested, event(8, 'code.tool.completed', message({}), 6), turn(9)];
  const result = report({ journal, checkpoints: [{ id: id(7), status: 'completed' }] });
  assert.deepEqual(result.edits, { applied: 1, unknown: 0 });
  assert.deepEqual(report({ journal }).edits, { applied: 0, unknown: 1 });
});

test('an unresolved start stays unknown despite a passing oracle and expected workspace bytes', () => {
  for (const status of ['unknown', 'completed']) {
    const result = report({ journal: [...session, ...nested],
      checkpoints: [{ id: id(7), status, path: 'secret-name.js' }], workspace: workspace('changed'), oracle: 'pass' });
    assert.deepEqual(result.edits, { applied: 0, unknown: 1 });
    assert.equal(result.approvals.decisions.approved, 1);
    assert.equal(result.turnStatus, 'unknown');
    assert.equal(result.journal, 'partial');
    assert.equal(result.oracle, 'pass');
    assert.deepEqual(result.workspace, { state: 'changed', scope: 'within_scope' });
    assert.equal(result.failureCategory, 'turn_incomplete');
    assert.equal(result.evidenceRef, 'offline-smoke:BUG-04');
    assert.doesNotMatch(JSON.stringify(result), /secret-name|SECRET|nested-1/);
  }
});

test('missing journal and checkpoint evidence is not a confirmed zero', () => {
  const result = report({ cli: [...session, turn(3)], workspace: workspace('changed'), oracle: 'pass' });
  assert.equal(result.turnStatus, 'completed');
  assert.deepEqual(result.edits, { applied: null, unknown: null });
  assert.equal(result.journal, 'missing');
  assert.equal(result.approvals.requests, null);
  assert.equal(result.oracle, 'pass');
  assert.equal(result.outcome, 'oracle_pass');
  assert.equal(result.workspace.state, 'changed');
});
