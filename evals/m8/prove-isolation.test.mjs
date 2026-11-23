import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';

const script = fileURLToPath(new URL('./prove-isolation.mjs', import.meta.url));

test('the project probe fails closed for a readable or missing file without exposing contents', (t) => {
  const workspace = mkdtempSync(join(tmpdir(), 'thras-isolation-test-'));
  t.after(() => rmSync(workspace, { recursive: true, force: true }));
  writeFileSync(join(workspace, 'fixture.txt'), 'm8-public-fixture\n');
  const readable = join(workspace, 'readable.txt');
  writeFileSync(readable, 'synthetic-protected-content');
  for (const path of [readable, join(workspace, 'missing.txt')]) {
    const result = spawnSync(process.execPath, [script, '--project-check', String(process.getuid()), path],
      { cwd: workspace, encoding: 'utf8', timeout: 5_000 });
    assert.equal(result.status, 1);
    assert.equal(result.stdout, '');
    assert.match(result.stderr, /expected OS access denial/);
    assert(!result.stderr.includes('synthetic-protected-content'));
  }
});
