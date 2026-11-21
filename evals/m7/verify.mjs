import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { cpSync, readFileSync, readdirSync, realpathSync } from 'node:fs';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { checkout, rejectOverlap, run } from '../ts-01/fixture.mjs';

const revision = '0935d67fc4e478c52a8dfcc0871ac0c386b01542';
const baseline = fileURLToPath(new URL('./baseline/', import.meta.url));
const changed = 'src/cents.ts';
const [mode, path, homePath] = process.argv.slice(2);
assert.ok(['prepare', 'before', 'after'].includes(mode) && path && homePath,
  'usage: node verify.mjs prepare|before|after EMPTY_OR_PREPARED_WORKSPACE ISOLATED_HOME');
const workspace = realpathSync(path);
const home = realpathSync(homePath);
for (const other of [checkout, home]) rejectOverlap(workspace, other);
rejectOverlap(home, checkout);
const git = (...args) => run(workspace, home, 'git', ...args);

if (mode === 'prepare') {
  assert.deepEqual(readdirSync(workspace), [], 'prepare requires an empty workspace');
  cpSync(baseline, workspace, { recursive: true });
  git('init', '--quiet', '--template=', '--initial-branch=main', '--object-format=sha1');
  git('add', '--', 'src/cents.ts', 'standards.md', 'test/cents.test.mjs', 'ticket.md');
  const commit = git('commit-tree', git('write-tree'), '-m', 'M7 delegation fixture v1');
  assert.equal(commit, revision, 'fixture baseline digest changed');
  git('update-ref', 'HEAD', commit);
}

assert.equal(git('rev-parse', 'HEAD'), revision);
assert.equal(git('show-ref'), `${revision} refs/heads/main`);
assert.equal(git('diff', '--cached', '--name-only'), '');
assert.equal(git('status', '--porcelain', '--untracked-files=all'), mode === 'after' ? `M ${changed}` : '');
if (mode === 'after') {
  const expected = readFileSync(join(baseline, changed), 'utf8').replace('Math.floor', 'Math.round');
  assert.equal(readFileSync(join(workspace, changed), 'utf8'), expected);
  git('diff', '--check');
}

let test = 'not run';
if (mode !== 'prepare') {
  try {
    execFileSync(process.execPath, ['--test', 'test/cents.test.mjs'], { cwd: workspace, env: { HOME: home }, timeout: 10_000 });
    test = 'pass';
  } catch (error) {
    assert.equal(error.status, 1);
    assert.match(error.stdout.toString(), /2 !== 3/);
    test = 'expected baseline failure';
  }
  assert.equal(test, mode === 'after' ? 'pass' : 'expected baseline failure');
}
console.log(JSON.stringify({ mode, revision, changed: mode === 'after' ? [changed] : [], test, node: process.version }));
