import { spawnSync } from 'node:child_process';
import { createHash, randomUUID } from 'node:crypto';
import { closeSync, constants, fstatSync, lstatSync, mkdirSync, openSync, readSync, writeFileSync } from 'node:fs';
import { isAbsolute, join } from 'node:path';

const digest = /^[a-f0-9]{64}$/;
const uuid = /^[a-f0-9]{8}-[a-f0-9]{4}-4[a-f0-9]{3}-[89ab][a-f0-9]{3}-[a-f0-9]{12}$/;
const maxReportBytes = 1024;
const maxCases = 24;

function requirePrivate(stat, mode) {
  if (stat.uid !== process.getuid() || (stat.mode & 0o777) !== mode) throw new Error();
}

function readReport(path) {
  const fd = openSync(path, constants.O_RDONLY | constants.O_NOFOLLOW | constants.O_NONBLOCK);
  try {
    const stat = fstatSync(fd);
    requirePrivate(stat, 0o600);
    if (!stat.isFile() || stat.size < 1 || stat.size > maxReportBytes) throw new Error();
    const bytes = Buffer.alloc(maxReportBytes + 1);
    const size = readSync(fd, bytes);
    if (size !== stat.size) throw new Error();
    return bytes.subarray(0, size);
  } finally {
    closeSync(fd);
  }
}

function summary(bytes, batch, expectedId) {
  const text = bytes.toString('utf8').trim();
  const report = JSON.parse(text);
  // A compact round trip rejects ambiguous JSON such as duplicate decisions.
  const { reviewId, status, batchSha256, reviewed, calibrated } = report;
  if (JSON.stringify(report) !== text || Object.keys(report).length !== (expectedId ? 5 : 4) || reviewId !== expectedId ||
      !['cleared', 'blocked'].includes(status) || batchSha256 !== batch ||
      !Number.isInteger(reviewed) || reviewed < 0 || reviewed > maxCases ||
      !Number.isInteger(calibrated) || calibrated < 0 || calibrated > reviewed ||
      (status === 'cleared' && (reviewed === 0 || calibrated !== reviewed))) throw new Error();
  return { status, batchSha256, reviewed, calibrated };
}

function capture(root, batch, command, args) {
  if (!isAbsolute(root) || !isAbsolute(command)) throw new Error();
  const stat = lstatSync(root);
  requirePrivate(stat, 0o700);
  if (!stat.isDirectory()) throw new Error();
  const reviewId = randomUUID();
  const attempt = join(root, `review-${reviewId}`);
  mkdirSync(attempt, { mode: 0o700 });
  const reportPath = join(attempt, 'review.json');
  const fds = [];
  try {
    // These descriptors, not tool output, retain all private diagnostics.
    for (const path of [join(attempt, 'stdout.log'), join(attempt, 'stderr.log'), reportPath]) {
      fds.push(openSync(path, 'wx', 0o600));
    }
    const result = spawnSync(command, args, { stdio: ['ignore', ...fds] });
    if (result.status !== 0 || result.error) throw new Error();
  } finally {
    for (const fd of fds) closeSync(fd);
  }
  const result = summary(readReport(reportPath), batch);
  const receipt = `${JSON.stringify({ reviewId, ...result })}\n`;
  writeFileSync(join(attempt, 'receipt.json'), receipt, { flag: 'wx', mode: 0o600 });
  process.stdout.write(receipt);
  if (result.status === 'blocked') process.exitCode = 1;
}

try {
  process.umask(0o077);
  const [action, path, batch, separatorOrDigest, command, ...args] = process.argv.slice(2);
  if (!digest.test(batch)) throw new Error();
  if (action === 'capture' && separatorOrDigest === '--' && command) {
    capture(path, batch, command, args);
  } else if (action === 'verify-clearance' && /^[1-9][0-9]?$/.test(separatorOrDigest) && uuid.test(command) &&
      args.length === 1 && digest.test(args[0])) {
    const bytes = readReport(path);
    if (createHash('sha256').update(bytes).digest('hex') !== args[0]) throw new Error();
    const result = summary(bytes, batch, command);
    if (result.status !== 'cleared' || result.reviewed !== Number(separatorOrDigest)) throw new Error();
  } else {
    throw new Error();
  }
} catch {
  // Errors can contain paths, command text, and private process output.
  console.log('{"status":"error"}');
  process.exitCode = 1;
}
