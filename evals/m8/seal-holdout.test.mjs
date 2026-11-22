import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { chmodSync, mkdtempSync, readFileSync, rmSync, statSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';

const script = fileURLToPath(new URL('./seal-holdout.mjs', import.meta.url));
const catalog = fileURLToPath(new URL('../case-catalog.yaml', import.meta.url));
const sha = (bytes) => createHash('sha256').update(bytes).digest('hex');
const seal = (path) => spawnSync(process.execPath, [script, path], { encoding: 'utf8', timeout: 5_000 });

function privateDir(t) {
  const dir = mkdtempSync(join(tmpdir(), 'thras-m8-seal-test-'));
  t.after(() => rmSync(dir, { recursive: true, force: true }));
  return dir;
}

test('writes one private split and emits only its digest, catalog provenance, time, and counts', (t) => {
  const dir = privateDir(t);
  const result = seal(dir);
  assert.equal(result.status, 0, result.stderr);
  const file = join(dir, 'holdout.private.json');
  const original = readFileSync(file);
  const { holdout, development, sealedAt, nonce } = JSON.parse(original);
  assert.equal(statSync(file).mode & 0o777, 0o600);
  assert.match(nonce, /^[a-f0-9]{64}$/);
  assert.equal(new Date(sealedAt).toISOString(), sealedAt);
  assert.equal(holdout.length, 6);
  assert(new Set(holdout.map((id) => id.split('-')[0])).size >= 4);
  assert.equal(development.length, 18);
  assert.equal(new Set([...development, ...holdout]).size, 24);
  for (const id of ['BUG-04', 'TS-01', 'BUG-01', 'BUG-02', 'BUG-03', 'BUG-06']) assert(development.includes(id));
  const expected = JSON.stringify({
    schema: 'thras.m8.holdout-receipt/v1', sealedAt, sha256: sha(original),
    catalogSha256: sha(readFileSync(catalog)), holdoutCount: 6, developmentCount: 18,
  });
  assert(result.stdout.trim() === expected, 'receipt must contain only its declared metadata');
  const rerun = seal(dir);
  assert.notEqual(rerun.status, 0);
  assert(!rerun.stdout, 'reseal must not issue a second receipt');
  assert(readFileSync(file).equals(original), 'reseal must preserve the manifest');
});

test('refuses shared storage and checkout storage without issuing a receipt', (t) => {
  const dir = privateDir(t);
  chmodSync(dir, 0o750);
  for (const [path, reason] of [[dir, /must be private/],
    [fileURLToPath(new URL('../../', import.meta.url)), /must be outside the checkout/]]) {
    const result = seal(path);
    assert.notEqual(result.status, 0);
    assert(!result.stdout, 'invalid storage must not produce a receipt');
    assert.match(result.stderr, reason);
  }
});
