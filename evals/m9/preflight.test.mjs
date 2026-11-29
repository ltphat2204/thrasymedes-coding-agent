import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { mkdtempSync, writeFileSync, existsSync, rmSync } from 'node:fs';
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
