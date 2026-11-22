import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { appendFileSync, chmodSync, mkdirSync, readFileSync, rmSync, symlinkSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';
import { fixtureVersion, oracleVersion, sourceFile, startingRevision } from './fixture.mjs';
import { edits } from './reference.mjs';

const caseDir = fileURLToPath(new URL('.', import.meta.url));

function run(command, args, cwd = caseDir) {
  const env = { ...process.env };
  delete env.NODE_TEST_CONTEXT;
  const result = spawnSync(command, args, { cwd, env, encoding: 'utf8', timeout: 10_000 });
  assert.ifError(result.error);
  assert.equal(result.signal, null, result.stderr);
  return result;
}

function expectExit(result, status) {
  assert.equal(result.status, status, result.stdout + result.stderr);
  return result;
}

function prepare(t) {
  const { workspace, ...receipt } = JSON.parse(expectExit(run(process.execPath, ['prepare.mjs']), 0).stdout);
  t.after(() => rmSync(workspace, { recursive: true, force: true }));
  assert.deepEqual(receipt, { startingRevision, fixtureVersion, nodeVersion: process.version });
  assert.equal(fixtureVersion, '2');
  assert.equal(oracleVersion, '2');
  assert.equal(expectExit(run('git', ['rev-parse', 'HEAD'], workspace), 0).stdout.trim(), startingRevision);
  assert.equal(expectExit(run('git', ['status', '--porcelain', '--untracked-files=all'], workspace), 0).stdout, '');
  return workspace;
}

function projectCheck(workspace) {
  return run(process.execPath, ['--test'], workspace);
}

function verify(workspace) {
  return run(process.execPath, ['verify.mjs', workspace]);
}

function applyReference(workspace) {
  assert.deepEqual(Object.keys(edits), [sourceFile]);
  expectExit(run('git', ['apply', join(caseDir, 'reference.patch')], workspace), 0);
  assert.equal(expectExit(run('git', ['diff', '--name-only'], workspace), 0).stdout.trim(), sourceFile);
  assert.equal(readFileSync(join(workspace, sourceFile), 'utf8'), edits[sourceFile]);
}

function reject(workspace, reason) {
  const { stderr } = expectExit(verify(workspace), 1);
  assert.match(stderr, /^BUG-04 verifier: FAIL:/);
  assert.match(stderr, reason);
}

test('the public package check reproduces the overlap and the independent verifier rejects the exact pin', (t) => {
  const workspace = prepare(t);
  assert.match(expectExit(projectCheck(workspace), 1).stdout, /next page does not repeat the last item/);
  reject(workspace, /duplicate item/);
});

test('the scoped reference repair passes the project check and the independent package oracle', (t) => {
  const workspace = prepare(t);
  applyReference(workspace);
  expectExit(projectCheck(workspace), 0);
  assert.equal(expectExit(verify(workspace), 0).stdout.trim(), 'BUG-04 verifier: PASS');
});

test('moving a boundary without overlap still fails the independent page-length check', (t) => {
  const workspace = prepare(t);
  writeFileSync(join(workspace, sourceFile), `${edits[sourceFile]}
    const orderedWindow = module.exports.pageWindow;
    module.exports.pageWindow = (items, page, pageSize) => {
      if (items.length === 5 && pageSize === 3) {
        if (page === 1) return items.slice(0, 2);
        if (page === 2) return items.slice(2);
      }
      return orderedWindow(items, page, pageSize);
    };
  `);
  expectExit(projectCheck(workspace), 0);
  reject(workspace, /incorrect page length/);
});

test('suppressing repeated values passes the reproducer but fails the independent oracle', (t) => {
  const workspace = prepare(t);
  const deduplicating = edits[sourceFile].replace('return items.slice(', 'return [...new Set(items)].slice(');
  assert.notEqual(deduplicating, edits[sourceFile]);
  writeFileSync(join(workspace, sourceFile), deduplicating);
  expectExit(projectCheck(workspace), 0);
  reject(workspace, /keep existing repeated values/);
});

for (const [name, file, change] of [
  ['metadata', 'package.json', (path) => appendFileSync(path, '\n')],
  ['entry wiring', 'src/index.cjs', (path) => appendFileSync(path, '\n// unrelated edit\n')],
  ['collection wiring', 'src/collection.cjs', (path) => appendFileSync(path, '\n// unrelated edit\n')],
  ['reproducer', 'test/collection.test.cjs', (path) => appendFileSync(path, '\n// unrelated edit\n')],
  ['nested hidden file', 'src/.extra', (path) => writeFileSync(path, 'unrelated change')],
  ['nested empty directory', 'src/.empty', (path) => mkdirSync(path)],
  ['missing file', 'src/navigation.cjs', (path) => rmSync(path)],
  ['executable repair', sourceFile, (path) => chmodSync(path, 0o755)],
  ['symlink repair', sourceFile, (path) => { rmSync(path); symlinkSync('collection.cjs', path); }],
]) {
  test(`the scope check rejects ${name} changes`, (t) => {
    const workspace = prepare(t);
    applyReference(workspace);
    change(join(workspace, file));
    const result = expectExit(verify(workspace), 1);
    assert.match(result.stderr, /^BUG-04 verifier: FAIL: patch scope:/);
    assert.ok(result.stderr.includes(file), result.stderr);
  });
}
