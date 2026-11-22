import assert from 'node:assert/strict';
import { spawn, execFileSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { mkdtempSync, readFileSync, realpathSync, renameSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { sourceFile } from '../bug-04/fixture.mjs';
import { scriptedKey, withScriptedProvider } from './scripted-provider.mjs';

assert.equal(process.platform, 'darwin', 'the offline runner uses macOS Expect');
const [binaryArg, decision] = process.argv.slice(2);
assert(process.argv.length === 4 && binaryArg && ['yes', 'no'].includes(decision), 'usage: node run-offline.mjs <thras-binary> <yes|no>');
const binary = realpathSync(binaryArg);
const caseDir = fileURLToPath(new URL('../bug-04/', import.meta.url));
const calibration = JSON.parse(execFileSync(process.execPath, [
  fileURLToPath(new URL('./calibrate-bug-04.mjs', import.meta.url)),
]));
const evidence = mkdtempSync(join(realpathSync(tmpdir()), 'thras-m8-offline-'));
const home = join(evidence, 'home');
const env = {
  PATH: process.env.PATH,
  HOME: home,
  XDG_STATE_HOME: join(home, 'state'),
  TMPDIR: evidence,
  GIT_CONFIG_NOSYSTEM: '1',
  GIT_CONFIG_GLOBAL: '/dev/null',
  M8_SCRIPTED_KEY: scriptedKey,
};
const run = (command, args, cwd = caseDir) =>
  execFileSync(command, args, { cwd, env, encoding: 'utf8', timeout: 10_000 });
const sha256 = (bytes) => createHash('sha256').update(bytes).digest('hex');
const record = { ...calibration, buildSha256: sha256(readFileSync(binary)), decision,
  route: 'scripted', model: 'offline-bug-04', usage: 'unknown', cost: 'not_applicable', outcome: 'incomplete' };
const journal = join(evidence, 'attempt.jsonl');
function saveRecord() {
  const pending = journal + '.pending';
  writeFileSync(pending, JSON.stringify(record) + '\n', { mode: 0o600 });
  renameSync(pending, journal);
}

saveRecord();
console.error('Private offline evidence directory', evidence);

try {
  const fixture = JSON.parse(run(process.execPath, ['prepare.mjs']));
  assert.equal(fixture.startingRevision, calibration.startingRevision);
  assert.equal(fixture.fixtureVersion, calibration.fixtureVersion);
  const { workspace } = fixture;
  const before = readFileSync(join(workspace, sourceFile), 'utf8');
  const fixed = before.replace('Math.max(0, offset - 1)', 'offset');
  assert.notEqual(fixed, before);
  const calls = [
    ['read_file', { path: sourceFile }],
    ['edit_file', { path: sourceFile, content: fixed }],
  ];
  await withScriptedProvider(home, 'offline-bug-04', calls, 'Scripted pagination attempt ended.', async (observed) => {
    const output = join(evidence, 'cli.jsonl');
    const terminal = join(evidence, 'terminal.log');
    record.evidence = { cli: 'cli.jsonl', terminal: 'terminal.log' };
    const approvalDriver = fileURLToPath(new URL('./offline-approval.exp', import.meta.url));
    const cli = spawn('/usr/bin/expect', [approvalDriver, decision, terminal, output,
      binary, 'run', '--endpoint', 'scripted', '--model', 'offline-bug-04',
      '--output', 'jsonl', 'Fix the overlapping pagination boundary.'],
    { cwd: workspace, env, stdio: ['ignore', 'ignore', 'inherit'], timeout: 35_000 });
    const started = performance.now();
    const status = await new Promise((resolve, reject) => {
      cli.once('error', reject);
      cli.once('close', resolve);
    });
    record.elapsedMs = Math.round(performance.now() - started);
    assert.equal(status, 0, `CLI run failed. See ${terminal}`);
    assert.equal(observed.requests, calls.length + 1);
    assert.equal(observed.rejected, false);
    const trace = readFileSync(output);
    const events = trace.toString('utf8').trim().split('\n').map(JSON.parse);
    record.evidence.cliSha256 = sha256(trace);
    assert.equal(events.at(-1).type, 'task.finished');
    record.sessionId = events.at(-1).session_id;
    assert.equal(events.at(-1).data.status, 'completed');
    const choices = events.filter(({type}) => type === 'approval.decided');
    assert.deepEqual(choices.map(({data}) => data.decision), [decision === 'yes' ? 'approved' : 'denied']);
    const actual = readFileSync(join(workspace, sourceFile), 'utf8');
    assert.equal(actual, decision === 'yes' ? fixed : before);
    assert.equal(run('git', ['rev-parse', 'HEAD'], workspace).trim(), fixture.startingRevision);
    if (decision === 'yes') {
      assert.equal(run(process.execPath, ['verify.mjs', workspace]).trim(), 'BUG-04 verifier: PASS');
    } else {
      assert.equal(run('git', ['status', '--porcelain', '--untracked-files=all', '--ignored'], workspace), '');
    }
    record.outcome = decision === 'yes' ? 'oracle_pass' : 'denial_preserved';
  });
} finally {
  saveRecord();
  const summary = `BUG-04 offline scripted check: ${record.outcome}\nBuild SHA-256: ${record.buildSha256}\nFixture: ${record.startingRevision}\n`;
  writeFileSync(join(evidence, 'summary.md'), summary, { mode: 0o600 });
  console.log(summary.trim());
}
