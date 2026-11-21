import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { mkdtempSync, readFileSync, realpathSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';

const caseDir = fileURLToPath(new URL('../bug-04/', import.meta.url));
const manifest = JSON.parse(readFileSync(new URL('./bug-04.json', import.meta.url), 'utf8'));
assert.equal(manifest.id, 'BUG-04');
assert.equal(typeof manifest.fixtureVersion, 'string');
assert.match(manifest.fixtureVersion, /^[1-9][0-9]*$/);
assert.match(manifest.startingRevision, /^[a-f0-9]{40}$/);

const temp = mkdtempSync(join(realpathSync(tmpdir()), 'thras-m8-calibration-'));
const env = {
  PATH: process.env.PATH,
  TMPDIR: temp,
  GIT_CONFIG_NOSYSTEM: '1',
  GIT_CONFIG_GLOBAL: '/dev/null',
};

function run(command, args, cwd = caseDir) {
  const result = spawnSync(command, args, { cwd, env, encoding: 'utf8', timeout: 10_000 });
  assert.ifError(result.error);
  return result;
}

function expectStatus(result, status) {
  assert.equal(result.status, status, result.stdout + result.stderr);
}

try {
  const prepared = run(process.execPath, ['prepare.mjs']);
  expectStatus(prepared, 0);
  const { workspace, fixtureVersion, startingRevision, nodeVersion } = JSON.parse(prepared.stdout);
  assert.equal(fixtureVersion, manifest.fixtureVersion);
  assert.equal(startingRevision, manifest.startingRevision);
  const head = run('git', ['rev-parse', 'HEAD'], workspace);
  expectStatus(head, 0);
  assert.equal(head.stdout.trim(), manifest.startingRevision);

  const verify = () => run(process.execPath, ['verify.mjs', workspace]);
  const baseline = verify();
  expectStatus(baseline, 1);
  assert.match(baseline.stderr, /^BUG-04 verifier: FAIL: .*duplicate item/m);

  expectStatus(run('git', ['apply', join(caseDir, 'reference.patch')], workspace), 0);
  const reference = verify();
  expectStatus(reference, 0);
  assert.equal(reference.stdout.trim(), 'BUG-04 verifier: PASS');

  console.log(JSON.stringify({ ...manifest, nodeVersion, baseline: 'rejected', reference: 'accepted' }));
} finally {
  rmSync(temp, { recursive: true, force: true });
}
