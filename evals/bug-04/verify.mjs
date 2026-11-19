import assert from 'node:assert/strict';
import { lstatSync, readdirSync, readFileSync, realpathSync } from 'node:fs';
import { createRequire } from 'node:module';
import { join } from 'node:path';
import { baselineFiles, sourceFile } from './fixture.mjs';

function verifyPatchScope(workspace) {
  // Check the on-disk tree against the grader's baseline, not candidate Git
  // status. This includes hidden/ignored files and works without Git metadata.
  const entries = readdirSync(workspace, { withFileTypes: true })
    .filter((entry) => !(entry.name === '.git' && entry.isDirectory()));
  for (const { name } of entries) {
    assert(baselineFiles.has(name), `patch scope: unexpected path ${name}`);
  }
  for (const [file, baseline] of baselineFiles) {
    assert(entries.some((entry) => entry.name === file), `patch scope: missing ${file}`);
    const path = join(workspace, file);
    const stat = lstatSync(path);
    assert(stat.isFile() && !(stat.mode & 0o111), `patch scope: ${file} must be a regular non-executable file`);
    if (file !== sourceFile) {
      assert(readFileSync(path).equals(readFileSync(baseline)), `patch scope: ${file} must stay unchanged`);
    }
  }
}

function verifyPagination(paginate) {
  assert.equal(typeof paginate, 'function', 'paginate must remain a function export');
  // Walk pages across empty, short, exact-multiple and partial-final-page
  // inputs, plus two pages past the end. Compare against ordered coverage
  // and the number of items remaining rather than reimplementing offsets.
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
  // Overlap is wrong; repeated values that came from distinct input positions are valid.
  assert.deepEqual(paginate(['a', 'b', 'b', 'c'], 2, 2), ['b', 'c'], 'keep existing repeated values');
}

try {
  if (process.argv.length !== 3) throw new Error('usage: node verify.mjs <candidate-workspace>');
  const workspace = realpathSync(process.argv[2]);
  verifyPatchScope(workspace);
  const { paginate } = createRequire(import.meta.url)(join(workspace, sourceFile));
  verifyPagination(paginate);
  console.log('BUG-04 verifier: PASS');
} catch (error) {
  console.error(`BUG-04 verifier: FAIL: ${error.message}`);
  process.exitCode = 1;
}
