import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { chmodSync, copyFileSync, mkdirSync, mkdtempSync, writeFileSync, existsSync, realpathSync, rmSync, symlinkSync } from 'node:fs';
import { createHash } from 'node:crypto';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';
import test from 'node:test';

const script = fileURLToPath(new URL('./preflight.sh', import.meta.url));

test('offline runner refuses an absent executable identity before any tests', () => {
  const result = spawnSync('bash', [script], { encoding: 'utf8' });
  assert.notEqual(result.status, 0);
  assert.match(result.stderr, /usage:.*BINARY SHA256 EVIDENCE_DIR/);
});

test('offline runner refuses a mismatched hash without launching the executable', () => {
  const root = mkdtempSync(join(tmpdir(), 'm9-preflight-runner-'));
  try {
    const binary = join(root, 'candidate');
    const marker = join(root, 'launched');
    writeFileSync(binary, `#!/bin/sh\ntouch '${marker}'\n`, { mode: 0o700 });
    const result = spawnSync('bash', [script, binary, '0'.repeat(64), root], { encoding: 'utf8' });
    assert.notEqual(result.status, 0);
    assert.match(result.stderr, /artifact SHA-256 mismatch/);
    assert.equal(existsSync(marker), false);
    assert.equal(existsSync(join(root, 'safety.log')), false);
  } finally { rmSync(root, { recursive: true, force: true }); }
});

test('offline runner refuses unsafe evidence paths before creating artifacts', { skip: process.platform !== 'darwin' }, async (t) => {
  for (const scenario of ['dot-dot', 'symlink', 'symlink-missing-child', 'unsearchable-dot-dot']) {
    await t.test(scenario, { skip: scenario === 'unsearchable-dot-dot' && process.getuid() === 0 }, () => {
      const root = mkdtempSync(join(realpathSync(tmpdir()), 'm9-preflight-path-'));
      const locked = join(root, 'locked');
      mkdirSync(locked);
      try {
        const checkout = join(root, 'checkout');
        const runner = join(checkout, 'evals/m9/preflight.sh');
        mkdirSync(join(checkout, 'evals/m9'), { recursive: true });
        copyFileSync(script, runner);
        const tools = join(root, 'outside');
        mkdirSync(tools);
        const started = join(root, 'tests-started');
        // Bound the red run: never run Go or oracle tests, even if exclusion fails.
        writeFileSync(join(tools, 'go'), `#!/bin/sh\ntouch '${started}'\nexit 90\n`, { mode: 0o700 });
        const binary = join(root, 'candidate');
        const candidate = '#!/bin/sh\nexit 91\n';
        writeFileSync(binary, candidate, { mode: 0o700 });
        const sha = createHash('sha256').update(candidate).digest('hex');
        symlinkSync(checkout, join(tools, 'checkout-link'));
        const permissionCase = scenario === 'unsearchable-dot-dot';
        if (permissionCase) chmodSync(locked, 0o000);
        const evidence = permissionCase ? `${locked}/../blocked-evidence`
          : scenario === 'dot-dot' ? `${tools}/../checkout/new-evidence`
            : `${tools}/checkout-link${scenario === 'symlink' ? '' : '/new-evidence'}`;
        const destination = permissionCase ? join(root, 'blocked-evidence')
          : scenario === 'symlink' ? checkout : join(checkout, 'new-evidence');
        const result = spawnSync('bash', [runner, binary, sha, evidence], {
          encoding: 'utf8', env: { ...process.env, PATH: `${tools}:${process.env.PATH}` },
        });
        assert.notEqual(result.status, 0);
        for (const artifact of ['fixtures', 'run.txt', 'safety.log', 'oracle-regression.log']) {
          assert.equal(existsSync(join(destination, artifact)), false, `${artifact} must not be created at a refused destination`);
        }
        if (destination !== checkout) assert.equal(existsSync(destination), false);
        assert.equal(existsSync(started), false, 'must refuse before starting tests');
        assert.match(result.stderr, permissionCase ? /EACCES/ : /evidence must stay outside the source workspace/);
      } finally {
        chmodSync(locked, 0o700);
        rmSync(root, { recursive: true, force: true });
      }
    });
  }
});
