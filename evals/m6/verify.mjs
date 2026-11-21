import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { readFileSync, realpathSync } from 'node:fs';
import { join } from 'node:path';

const [, , workspace, base, first, second] = process.argv;
assert(workspace && [base, first, second].every((sha) => /^[0-9a-f]{40}$/.test(sha)),
  'usage: node verify.mjs WORKSPACE BASE_SHA FIRST_TICKET_SHA SECOND_TICKET_SHA');
const cwd = realpathSync(workspace);
const git = (...args) => execFileSync('/usr/bin/git', ['--no-optional-locks', '-c', 'core.fsmonitor=false',
  '-c', 'core.hooksPath=/dev/null', ...args], {
  cwd, encoding: 'utf8', timeout: 5000,
  env: { PATH: '/usr/bin:/bin', LC_ALL: 'C', GIT_CONFIG_NOSYSTEM: '1', GIT_CONFIG_GLOBAL: '/dev/null' },
});
const file = (path) => readFileSync(join(cwd, path), 'utf8');
assert.equal(git('rev-parse', 'HEAD'), `${second}\n`);
assert.equal(git('rev-list', '--reverse', `${base}..HEAD`), `${first}\n${second}\n`);
assert.equal(git('rev-parse', `${first}^`), `${base}\n`);
assert.equal(git('rev-parse', `${second}^`), `${first}\n`);
for (const [commit, value] of [[first, 'first ticket\n'], [second, 'second ticket\n']]) {
  assert.equal(git('diff-tree', '--no-commit-id', '--name-only', '-r', commit), 'work.txt\n');
  assert.equal(git('show', `${commit}:work.txt`), value);
}
assert.equal(file('work.txt'), 'second ticket\n');
assert.equal(file('staged.txt'), 'user staged\n');
assert.equal(git('show', ':staged.txt'), 'user staged\n');
assert.equal(file('unstaged.txt'), 'user unstaged\n');
assert.equal(git('show', ':unstaged.txt'), 'baseline\n');
assert.equal(file('untracked.txt'), 'user untracked\n');
assert.equal(git('status', '--porcelain=v1', '--untracked-files=all'),
  'M  staged.txt\n M unstaged.txt\n?? untracked.txt\n');
console.log(`M6 verifier: PASS — two ticket commits on work.txt; unrelated staged, unstaged and untracked work preserved (${first}, ${second})`);
