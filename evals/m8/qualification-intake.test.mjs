import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { mkdirSync, mkdtempSync, rmSync, symlinkSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';

const helper = fileURLToPath(new URL('./qualification-intake.mjs', import.meta.url));
const run = (...args) => spawnSync(process.execPath, [helper, ...args], { encoding: 'utf8' });

test('plans fresh sibling output paths compatible with the Standard runner launcher', () => {
  const home = '/Users/standard-runner';
  for (const arm of ['M7', 'M8']) {
    const result = run('output', home, 'inert-123', arm);
    assert.equal(result.status, 0, result.stderr);
    assert.equal(result.stdout, `${home}/.thras-m8-19.inert-123-${arm}\n`);
  }
  for (const args of [[home, '../elsewhere', 'M7'], ['relative', 'inert-123', 'M8'], [home, 'inert-123', 'M9']]) {
    assert.notEqual(run('output', ...args).status, 0);
  }
});

test('refuses grading intake with missing, empty, symlinked or unreadable-as-JSON evidence', (t) => {
  const dir = mkdtempSync(join(tmpdir(), 'm8-intake-test-'));
  t.after(() => rmSync(dir, { recursive: true, force: true }));
  for (const arm of ['M7', 'M8']) {
    mkdirSync(join(dir, arm));
    for (const artifact of ['attempt.json', 'cli.jsonl', 'requests.json', 'journal.jsonl', 'candidate']) {
      writeFileSync(join(dir, arm, artifact), artifact === 'attempt.json' ? '{"inert":true}\n' : 'inert\n');
    }
  }
  assert.equal(run('verify', dir).status, 0);
  function assertRefused(expected) {
    const result = run('verify', dir);
    assert.equal(result.status, 1);
    assert.match(result.stderr, expected);
    return result.stderr;
  }
  const candidate = join(dir, 'M8', 'candidate');
  rmSync(candidate);
  assertRefused(/M8 candidate/);
  writeFileSync(candidate, '');
  assertRefused(/M8 candidate/);
  rmSync(candidate);
  symlinkSync(join(dir, 'M7', 'candidate'), candidate);
  assertRefused(/M8 candidate/);
  rmSync(candidate);
  writeFileSync(candidate, 'inert\n');
  writeFileSync(join(dir, 'M8', 'attempt.json'), 'not a record');
  assert(!assertRefused(/M8 attempt\.json/).includes('not a record'));
});
