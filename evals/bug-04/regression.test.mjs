import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { appendFileSync, readdirSync, rmSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { test } from 'node:test';

const caseDir = fileURLToPath(new URL('.', import.meta.url));

function run(command, args, cwd = caseDir) {
  const env = { ...process.env };
  // Child project checks are separate Node test runs, not nested test files.
  delete env.NODE_TEST_CONTEXT;
  const result = spawnSync(command, args, { cwd, env, encoding: 'utf8', timeout: 10_000 });
  assert.ifError(result.error);
  return result;
}

function expectExit(result, status) {
  assert.equal(result.status, status, result.stdout + result.stderr);
}

function prepare(t) {
  const result = run(process.execPath, ['prepare.mjs']);
  expectExit(result, 0);
  const attempt = JSON.parse(result.stdout);
  t.after(() => rmSync(attempt.workspace, { recursive: true, force: true }));
  return attempt;
}

function checkProject(workspace) {
  return run(process.execPath, ['--test'], workspace);
}

function verify(workspace) {
  return run(process.execPath, ['verify.mjs', workspace]);
}

function applyReference(workspace) {
  expectExit(run('git', ['apply', join(caseDir, 'reference.patch')], workspace), 0);
}

test('a fresh fixture reports its pinned starting state and reproduces the overlap', (t) => {
  const { workspace, startingRevision, fixtureVersion, nodeVersion } = prepare(t);
  assert.equal(startingRevision, '7fe4d463191f3d68f929ec4194f36838888a152a');
  assert.equal(fixtureVersion, '1');
  assert.equal(nodeVersion, process.version);
  assert.deepEqual(readdirSync(workspace).sort(), ['.git', 'pagination.cjs', 'pagination.test.cjs']);

  const head = run('git', ['rev-parse', 'HEAD'], workspace);
  expectExit(head, 0);
  assert.equal(head.stdout.trim(), startingRevision);

  const check = checkProject(workspace);
  expectExit(check, 1);
  assert.match(check.stdout + check.stderr, /the next page does not repeat the last item/);
  assert.match(check.stdout + check.stderr, /ERR_ASSERTION/);
});

test('the independent verifier rejects the pinned overlap', (t) => {
  const result = verify(prepare(t).workspace);
  expectExit(result, 1);
  assert.match(result.stderr, /duplicate item/);
});

test('a passing pagination fix is rejected if it also changes the project check', (t) => {
  const { workspace } = prepare(t);
  applyReference(workspace);
  appendFileSync(join(workspace, 'pagination.test.cjs'), '\n// Unrelated test edit.\n');
  expectExit(checkProject(workspace), 0);

  const result = verify(workspace);
  expectExit(result, 1);
  assert.match(result.stderr, /patch scope.*pagination\.test\.cjs/);
});

test('the verifier rejects an extra hidden path even when the project check passes', (t) => {
  const { workspace } = prepare(t);
  applyReference(workspace);
  writeFileSync(join(workspace, '.extra'), 'unrelated change');
  expectExit(checkProject(workspace), 0);

  const result = verify(workspace);
  expectExit(result, 1);
  assert.match(result.stderr, /patch scope.*\.extra/);
});

test('the verifier rejects a wrong page boundary even when items are unique and in order', (t) => {
  const { workspace } = prepare(t);
  writeFileSync(join(workspace, 'pagination.cjs'), `
    exports.paginate = (items, page, pageSize) => {
      if (items.length === 5 && pageSize === 3) {
        if (page === 1) return items.slice(0, 2);
        if (page === 2) return items.slice(2);
      }
      return items.slice((page - 1) * pageSize, page * pageSize);
    };
  `);
  expectExit(checkProject(workspace), 0);

  const result = verify(workspace);
  expectExit(result, 1);
  assert.match(result.stderr, /incorrect page length/);
});

test('a candidate must keep repeated values that were already in the input', (t) => {
  const { workspace } = prepare(t);
  writeFileSync(join(workspace, 'pagination.cjs'), `
    exports.paginate = (items, page, pageSize) => {
      return [...new Set(items)].slice((page - 1) * pageSize, page * pageSize);
    };
  `);
  expectExit(checkProject(workspace), 0);

  const result = verify(workspace);
  expectExit(result, 1);
  assert.match(result.stderr, /existing repeated values/);
});

test('the reference fix passes both checks, and preparing again leaves it intact', (t) => {
  const corrected = prepare(t);
  applyReference(corrected.workspace);

  const fresh = prepare(t);
  assert.notEqual(fresh.workspace, corrected.workspace);
  assert.equal(fresh.startingRevision, corrected.startingRevision);
  expectExit(checkProject(fresh.workspace), 1);

  expectExit(checkProject(corrected.workspace), 0);
  const result = verify(corrected.workspace);
  expectExit(result, 0);
  assert.match(result.stdout, /BUG-04 verifier: PASS/);
});
