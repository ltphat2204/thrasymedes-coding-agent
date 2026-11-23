import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { chmodSync, mkdtempSync, readFileSync, readdirSync, rmSync, statSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';

const cli = fileURLToPath(new URL('./custody-review.mjs', import.meta.url));
const run = (...args) => spawnSync(process.execPath, [cli, ...args], { encoding: 'utf8' });
const sha256 = (text) => createHash('sha256').update(text).digest('hex');
const batch = sha256('synthetic batch');
const summary = { status: 'cleared', batchSha256: batch, reviewed: 2, calibrated: 2 };
const canary = 'synthetic-restricted-canary';

function capture(t, report, exit = 0, options = {}) {
  const dir = mkdtempSync(join(tmpdir(), 'custody-review-'));
  t.after(() => rmSync(dir, { recursive: true, force: true }));
  if (options.insecure) chmodSync(dir, 0o755);
  const command = `import { writeFileSync } from 'node:fs';
    console.log(${JSON.stringify(canary)});
    console.error(${JSON.stringify(canary)});
    writeFileSync(3, ${JSON.stringify(report)});
    process.exitCode = ${exit};`;
  const result = run('capture', dir, batch, '--', ...(options.missing ? [join(dir, canary)] : [process.execPath, '-e', command]));
  assert.equal(result.error, undefined);
  for (const stream of [result.stdout, result.stderr]) {
    assert(!stream.includes(canary));
    assert(!stream.includes(dir));
  }
  return { ...result, dir };
}

function retained(dir) {
  const [attempt] = readdirSync(dir);
  assert.match(attempt, /^review-/);
  const path = join(dir, attempt);
  assert.equal(statSync(path).mode & 0o777, 0o700);
  return path;
}

test('captures both streams privately and clearance requires the exact batch and out-of-band receipt digest', (t) => {
  const result = capture(t, JSON.stringify(summary));
  assert.equal(result.status, 0, result.stderr);
  const { reviewId, ...actual } = JSON.parse(result.stdout);
  assert.deepEqual(actual, summary);
  assert.match(reviewId, /^[a-f0-9-]{36}$/);
  assert.equal(result.stderr, '');
  const attempt = retained(result.dir);
  for (const name of ['stdout.log', 'stderr.log']) {
    const log = join(attempt, name);
    assert.equal(statSync(log).mode & 0o777, 0o600);
    assert.equal(readFileSync(log, 'utf8'), `${canary}\n`);
  }
  const receipt = join(attempt, 'receipt.json');
  assert.equal(readFileSync(receipt, 'utf8'), result.stdout);
  const verify = (path = receipt, batchId = batch, count = '2', attemptId = reviewId, hash = sha256(result.stdout)) =>
    run('verify-clearance', path, batchId, count, attemptId, hash).status;
  assert.equal(verify(), 0);
  assert.notEqual(verify(receipt, sha256('other batch')), 0);
  assert.notEqual(verify(receipt, batch, '3'), 0);
  assert.notEqual(verify(receipt, batch, '2', reviewId, sha256('other receipt')), 0);
  const next = capture(t, JSON.stringify(summary));
  assert.notEqual(verify(receipt, batch, '2', JSON.parse(next.stdout).reviewId), 0);
  const failed = capture(t, JSON.stringify(summary), 1);
  const raw = join(retained(failed.dir), 'review.json');
  assert.notEqual(verify(raw, batch, '2', reviewId, sha256(readFileSync(raw))), 0);
});

test('failed, malformed, oversized, unexpected and blocked reports cannot clear staging or leak diagnostics', (t) => {
  for (const [report, exit, status] of [
    [JSON.stringify(summary), 1, 'error'],
    [`not JSON: ${canary}`, 0, 'error'],
    [canary.repeat(4096), 0, 'error'],
    [JSON.stringify({ ...summary, details: canary }), 0, 'error'],
    [`{"status":"blocked",${JSON.stringify(summary).slice(1)}`, 0, 'error'],
    [JSON.stringify({ ...summary, batchSha256: sha256('wrong batch') }), 0, 'error'],
    [JSON.stringify({ ...summary, calibrated: 1 }), 0, 'error'],
    [JSON.stringify({ ...summary, status: 'blocked' }), 0, 'blocked'],
  ]) {
    const result = capture(t, report, exit);
    assert.notEqual(result.status, 0);
    assert.equal(JSON.parse(result.stdout).status, status);
    const attempt = retained(result.dir);
    assert.equal(readFileSync(join(attempt, 'review.json'), 'utf8'), report);
    assert.equal(readFileSync(join(attempt, 'stderr.log'), 'utf8'), `${canary}\n`);
    if (status === 'blocked') {
      const { reviewId } = JSON.parse(result.stdout);
      assert.notEqual(run('verify-clearance', join(attempt, 'receipt.json'), batch, '2', reviewId, sha256(result.stdout)).status, 0);
    } else {
      assert(!readdirSync(attempt).includes('receipt.json'));
    }
  }
});

test('rehearses the handoff: a calibrated batch with an exposure record stays blocked', (t) => {
  const dir = mkdtempSync(join(tmpdir(), 'custody-handoff-'));
  t.after(() => rmSync(dir, { recursive: true, force: true }));
  const reviewer = `import { createHash } from 'node:crypto';
    import { readFileSync, writeFileSync } from 'node:fs';
    const [index, expectedDigest] = process.argv.slice(1);
    const bytes = readFileSync(index);
    const batchSha256 = createHash('sha256').update(bytes).digest('hex');
    const cases = JSON.parse(bytes);
    console.log(cases.map(entry => entry.reference));
    console.error(cases.map(entry => entry.exposure));
    if (batchSha256 !== expectedDigest) process.exit(1);
    const calibrated = cases.filter(entry => entry.verdicts.join(',') === 'reject,reject,accept').length;
    const cleared = calibrated === cases.length && cases.every(entry => entry.exposure === null);
    writeFileSync(3, JSON.stringify({ status: cleared ? 'cleared' : 'blocked', batchSha256,
      reviewed: cases.length, calibrated }));`;
  const review = (exposure) => {
    const bytes = JSON.stringify(Array.from({ length: 11 }, (_, i) => ({
      reference: `${canary}-reference-${i}`, exposure: i === 0 ? exposure : null,
      verdicts: ['reject', 'reject', 'accept'],
    })));
    const digest = sha256(bytes);
    const index = join(dir, `${digest}.json`);
    writeFileSync(index, bytes, { flag: 'wx', mode: 0o600 });
    const result = run('capture', dir, digest, '--', process.execPath, '--input-type=module', '-e', reviewer, index, digest);
    assert.equal(result.stderr, '');
    assert(!result.stdout.includes(canary));
    assert(!result.stdout.includes(dir));
    const { reviewId, status, batchSha256, reviewed, calibrated, ...extra } = JSON.parse(result.stdout);
    assert.match(reviewId, /^[a-f0-9-]{36}$/);
    assert.deepEqual({ batchSha256, reviewed, calibrated, extra }, { batchSha256: digest, reviewed: 11, calibrated: 11, extra: {} });
    const attempt = join(dir, `review-${reviewId}`);
    assert(readFileSync(join(attempt, 'stdout.log'), 'utf8').includes(`${canary}-reference-0`));
    if (exposure) assert(readFileSync(join(attempt, 'stderr.log'), 'utf8').includes(exposure));
    return { result, reviewId, status, digest, receipt: join(attempt, 'receipt.json') };
  };
  const verify = (review, receipt = review.receipt) => run('verify-clearance', receipt, review.digest,
    '11', review.reviewId, sha256(review.result.stdout));

  const blocked = review(`${canary}-exposure`);
  assert.equal(blocked.result.status, 1);
  assert.equal(blocked.status, 'blocked');
  assert.equal(verify(blocked).status, 1);

  const cleared = review(null);
  assert.equal(cleared.result.status, 0);
  assert.equal(cleared.status, 'cleared');
  assert.equal(verify(cleared).status, 0);
  assert.equal(verify(cleared, blocked.receipt).status, 1);
});

test('fails closed on an insecure custody root and on spawn errors', (t) => {
  const insecure = capture(t, JSON.stringify(summary), 0, { insecure: true });
  assert.notEqual(insecure.status, 0);
  assert.deepEqual(readdirSync(insecure.dir), []);
  const missing = capture(t, JSON.stringify(summary), 0, { missing: true });
  assert.notEqual(missing.status, 0);
  assert.equal(JSON.parse(missing.stdout).status, 'error');
});
