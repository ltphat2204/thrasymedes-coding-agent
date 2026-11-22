import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { mkdtempSync, readFileSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';
import { contextFixtures } from './context-fixtures.mjs';
import { workflowFixtures } from './workflow-fixtures.mjs';

const readLines = (file) => readFileSync(file, 'utf8').trimEnd().split('\n').map(JSON.parse);
const readJournal = (dir, id, sessionId) => readLines(join(dir, id, 'state/thras/sessions', sessionId, 'session.jsonl'));

const runner = fileURLToPath(new URL('./run-smoke-offline.mjs', import.meta.url));
const integration = { skip: process.platform !== 'darwin' || !process.env.THRAS_M8_BINARY };
for (const [suite, prefix, count, noEdit] of [
  ['refactors', 'REF', 4, []],
  ['node-workspaces', 'NODE', 3, [2]],
  ['workflows', 'FLOW', 3, [2, 3]],
  ['context', 'CTX', 3, []],
]) {
  const tools = suite === 'node-workspaces' ? process.env.THRAS_TS01_TOOLCHAIN : undefined;
  const skip = integration.skip || (suite === 'node-workspaces' && !tools);
  test(`calibrates and independently grades the ${suite} through the production CLI`, { skip }, (t) => {
    const dir = mkdtempSync(join(tmpdir(), `thras-m8-${suite}-`));
    t.after(() => rmSync(dir, { recursive: true, force: true }));
    const run = () => JSON.parse(execFileSync(process.execPath,
      [runner, `--${suite}`, process.env.THRAS_M8_BINARY, ...(tools ? [tools] : []), dir], { encoding: 'utf8', timeout: 120_000 }));
    const summary = run();
    assert.equal(summary.started, count);
    assert.equal(summary.oracle_pass, count);
    for (const [i, attempt] of summary.attempts.entries()) {
      const id = `${prefix}-0${i + 1}`;
      const record = JSON.parse(readFileSync(join(dir, id, 'attempt.json'), 'utf8'));
      assert.equal(attempt.evidenceRef, `offline-${suite}:${id}`);
      assert.match(record.startingRevision, /^[a-f0-9]{40}$/);
      assert.equal(record.oracleEvidence.status, 0);
      assert.equal(attempt.journal, 'complete');
      assert.equal(attempt.edits.unknown, 0);
      const patch = readFileSync(join(dir, id, 'candidate.patch'), 'utf8');
      if (noEdit.includes(i + 1)) {
        assert.equal(attempt.edits.applied, 0);
        assert.equal(patch, '');
        assert.equal(attempt.workspace.state, 'unchanged');
        assert.equal(record.attemptOracle, 'pass');
      } else {
        assert.deepEqual(record.calibration, { baseline: 'rejected', reference: 'accepted' });
        assert(attempt.edits.applied > 0);
        assert.match(patch, /^diff --git /);
      }
      assert.equal(attempt.workspace.scope, 'within_scope');
      if (prefix === 'FLOW' && i > 0) {
        const journal = readJournal(dir, id, record.sessionId);
        const cli = readLines(join(dir, id, 'cli.jsonl'));
        const { assess } = workflowFixtures[id];
        assert.equal(assess(journal, cli), true);
        if (i === 1) {
          const request = journal.find(({ type }) => type === 'model.response').data.message.items.find(({ call }) => call);
          request.call.name = 'edit_file';
        } else {
          const read = journal.find(({ type }) => type === 'tool.completed');
          read.data.result.content += '\nnot the pinned diff';
        }
        assert.equal(assess(journal, cli), false, 'reject mutation before clarification or an unpinned review input');
      }
      if (prefix === 'CTX') {
        assert.equal(record.attemptOracle, 'pass');
        assert.equal(record.phases.length, i === 0 ? 1 : 2);
        if (i === 1) assert.equal(record.phases[0].sessionId, record.phases[1].sessionId);
        if (i === 2) assert.notEqual(record.phases[0].sessionId, record.phases[1].sessionId);
        const payloads = readFileSync(join(dir, id, 'model-requests.json'));
        assert.equal(createHash('sha256').update(payloads).digest('hex'), record.modelRequestsSha256);
        const journals = record.phases.map(({ sessionId }) => readJournal(dir, id, sessionId));
        if (i === 1) {
          const boundary = journals[0].findIndex(({ type }) => type === 'task.finished') + 1;
          journals[0] = journals[0].slice(0, boundary);
          journals[1] = journals[1].slice(boundary);
        }
        const { assess } = contextFixtures[id];
        const requests = JSON.parse(payloads);
        assert.equal(assess(journals, [], requests), true);
        assert.equal(assess(journals, [], []), false, 'passing files without captured projection are insufficient');
        if (i > 0) {
          const replay = journals[0].filter(({ type }) => type === 'tool.started' || type === 'tool.completed');
          assert.equal(assess([journals[0], [...replay, ...journals[1]]], [], requests), false,
            'a correct final patch cannot excuse replay');
        }
      }
    }
    assert.deepEqual(run(), summary, 'the frozen batch is not replayed');
  });
}
