import assert from 'node:assert/strict';
import { execFileSync, spawn } from 'node:child_process';
import { createHash } from 'node:crypto';
import { mkdirSync, openSync, closeSync, readFileSync, writeFileSync } from 'node:fs';
import { homedir } from 'node:os';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const suite = dirname(fileURLToPath(import.meta.url));
const { runnerUid, buildSha256, startingRevision } = JSON.parse(readFileSync(join(suite, 'live-bug-04.json')));
assert.equal(process.platform, 'darwin');
assert(process.getuid() !== 0 && process.getuid() === runnerUid, 'run as the dedicated Standard account');
assert(process.stdin.isTTY && process.stderr.isTTY, 'run in a Terminal for human approvals');
const binary = join(suite, 'thras');
const sha = (bytes) => createHash('sha256').update(bytes).digest('hex');
assert.equal(sha(readFileSync(binary)), buildSha256);
const home = homedir();
const root = join(home, '.thras-m8-live-smoke-v1');
const slot = join(root, 'BUG-04');
const env = {
  PATH: '/usr/local/bin:/usr/bin:/bin', HOME: home,
  GIT_CONFIG_NOSYSTEM: '1', GIT_CONFIG_GLOBAL: '/dev/null',
};
const model = 'gpt-6-luna';
const catalog = execFileSync(binary, ['models', 'list', '--provider', 'chatgpt'], { env, cwd: suite, encoding: 'utf8', timeout: 35_000 });
assert(catalog.split('\n').some((line) => line.split(/\s+/)[0] === model), 'authorized model not available on this account');
mkdirSync(root, { recursive: true, mode: 0o700 });
mkdirSync(slot, { mode: 0o700 }); // Exclusive: an already-started slot is never replayed.
const record = { id: 'BUG-04', buildSha256, startingRevision, route: 'chatgpt', model, startedAt: new Date().toISOString() };
const journal = join(slot, 'started.json');
writeFileSync(journal, JSON.stringify(record) + '\n', { flag: 'wx', mode: 0o600 });
Object.assign(env, { TMPDIR: slot, XDG_STATE_HOME: join(slot, 'state') });
const { workspace, startingRevision: prepared } = JSON.parse(execFileSync(process.execPath, [join(suite, 'prepare.mjs')], {
  env, cwd: suite, encoding: 'utf8', timeout: 15_000,
}));
assert.equal(prepared, startingRevision);
console.error(`BUG-04 live workspace: ${workspace}`);
console.error(`Private evidence: ${slot}`);
const output = join(slot, 'cli.jsonl');
const fd = openSync(output, 'wx', 0o600);
const started = performance.now();
let expired = false;
try {
  const cli = spawn(binary, ['run', '--provider', 'chatgpt', '--model', model, '--workflow', 'direct',
    '--output', 'jsonl', 'Fix the overlapping pagination boundary.'], { cwd: workspace, env, stdio: ['inherit', fd, 'inherit'] });
  const done = await new Promise((resolve, reject) => {
    const deadline = setTimeout(() => { expired = true; cli.kill('SIGKILL'); }, 600_000);
    const stop = () => cli.kill('SIGTERM');
    const cleanup = () => {
      clearTimeout(deadline);
      process.off('SIGINT', stop);
      process.off('SIGTERM', stop);
    };
    process.once('SIGINT', stop);
    process.once('SIGTERM', stop);
    cli.once('error', (error) => { cleanup(); reject(error); });
    cli.once('close', (status, signal) => { cleanup(); resolve({ status, signal }); });
  });
  Object.assign(record, done, { elapsedMs: Math.round(performance.now() - started), expired, workspace,
    traceSha256: sha(readFileSync(output)), outcome: 'ungraded' });
  writeFileSync(join(slot, 'finished.json'), JSON.stringify(record) + '\n', { flag: 'wx', mode: 0o600 });
  console.log(JSON.stringify(record));
  if (expired || done.status !== 0) process.exitCode = 1;
} finally {
  closeSync(fd);
}
