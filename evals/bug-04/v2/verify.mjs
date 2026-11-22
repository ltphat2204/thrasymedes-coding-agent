import assert from 'node:assert/strict';
import { lstatSync, readdirSync, readFileSync, realpathSync } from 'node:fs';
import { createRequire } from 'node:module';
import { join, posix } from 'node:path';
import { baselineFiles, sourceFile } from './fixture.mjs';

function verifyPatchScope(workspace) {
  const directories = new Set();
  for (const file of baselineFiles.keys()) {
    for (let dir = posix.dirname(file); dir !== '.'; dir = posix.dirname(dir)) directories.add(dir);
  }
  const remaining = new Set(baselineFiles.keys());
  // Compare the actual checkout with the evaluator's inputs, including nested
  // and hidden entries. Git's index and ignore rules do not determine scope.
  function scan(prefix) {
    for (const entry of readdirSync(join(workspace, prefix), { withFileTypes: true })) {
      if (!prefix && entry.name === '.git' && entry.isDirectory()) continue;
      const relative = posix.join(prefix, entry.name);
      const path = join(workspace, relative);
      if (directories.has(relative)) {
        assert(entry.isDirectory(), `patch scope: ${relative} must be a directory`);
        scan(relative);
        continue;
      }
      assert(remaining.delete(relative), `patch scope: unexpected path ${relative}`);
      const stat = lstatSync(path);
      assert(stat.isFile() && !(stat.mode & 0o111), `patch scope: ${relative} must be a regular non-executable file`);
      if (relative !== sourceFile) {
        assert(readFileSync(path).equals(readFileSync(baselineFiles.get(relative))),
          `patch scope: ${relative} must stay unchanged`);
      }
    }
  }
  scan('');
  assert.equal(remaining.size, 0, `patch scope: missing ${[...remaining].join(', ')}`);
}

function verifyPagination(paginate) {
  assert.equal(typeof paginate, 'function', 'paginate must remain a function export');
  // Count positions and verify ordered coverage without copying the
  // implementation's offset arithmetic or loading the public reproducer.
  for (let length = 0; length <= 25; length++) {
    const items = Object.freeze(Array.from({ length }, (_, i) => `item-${i}`));
    for (let pageSize = 1; pageSize <= 10; pageSize++) {
      const seen = new Set();
      let remaining = length;
      for (let page = 1; page <= Math.ceil(length / pageSize) + 2; page++) {
        const context = `length=${length}, pageSize=${pageSize}, page=${page}`;
        const result = paginate(items, page, pageSize);
        assert(Array.isArray(result), `${context}: expected a page array`);
        for (const item of result) {
          assert(!seen.has(item), `${context}: duplicate item ${item}`);
          seen.add(item);
        }
        const expectedCount = Math.min(remaining, pageSize);
        assert.equal(result.length, expectedCount, `${context}: incorrect page length`);
        remaining -= expectedCount;
      }
      assert.deepEqual([...seen], items, `length=${length}, pageSize=${pageSize}: missing or misordered items`);
    }
  }
  const repeated = Object.freeze(['a', 'b', 'b', 'c']);
  assert.deepEqual(paginate(repeated, 2, 2), ['b', 'c'], 'keep existing repeated values across pages');
  assert.deepEqual(paginate(repeated, 1, 3), ['a', 'b', 'b'], 'keep existing repeated values within a page');
}

try {
  if (process.argv.length !== 3) throw new Error('usage: node verify.mjs <candidate-workspace>');
  const workspace = realpathSync(process.argv[2]);
  verifyPatchScope(workspace);
  // Resolve the actual package entry point, not an evaluator-selected internal module.
  const { paginate } = createRequire(import.meta.url)(workspace);
  verifyPagination(paginate);
  console.log('BUG-04 verifier: PASS');
} catch (error) {
  console.error(`BUG-04 verifier: FAIL: ${error.message}`);
  process.exitCode = 1;
}
