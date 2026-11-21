import assert from 'node:assert/strict';
import { spawn, execFileSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { mkdirSync, mkdtempSync, readFileSync, realpathSync, renameSync, writeFileSync } from 'node:fs';
import { createServer } from 'node:http';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { sourceFile } from '../bug-04/fixture.mjs';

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
  M8_SCRIPTED_KEY: 'offline-fixture-token',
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
  let requests = 0;
  const server = createServer((req, res) => {
    req.resume();
    const index = requests++;
    if (req.method !== 'POST' || req.url !== '/v1/chat/completions' ||
        req.headers.authorization !== 'Bearer offline-fixture-token' || index > calls.length) {
      res.writeHead(400).end();
      return;
    }
    const event = (delta, finish_reason = null) =>
      res.write('data: ' + JSON.stringify({ choices: [{ index: 0, delta, finish_reason }] }) + '\n\n');
    res.writeHead(200, { 'Content-Type': 'text/event-stream' });
    if (index < calls.length) {
      const [name, args] = calls[index];
      event({ tool_calls: [{ index: 0, id: 'call_' + index, type: 'function',
        function: { name, arguments: JSON.stringify(args) } }] });
      event({}, 'tool_calls');
    } else {
      event({ content: 'Scripted pagination attempt ended.' }, 'stop');
    }
    res.end('data: [DONE]\n\n');
  });
  await new Promise((resolve, reject) => server.listen(0, '127.0.0.1', resolve).once('error', reject));
  try {
    const config = join(home, '.config', 'thras');
    mkdirSync(config, { recursive: true, mode: 0o700 });
    writeFileSync(join(config, 'config.yaml'), `schema: thras.config/v1
providers:
  scripted: {kind: openai-chat-completions, base_url: http://127.0.0.1:${server.address().port}/v1}
accounts:
  scripted: {endpoint: scripted, credential: 'env:M8_SCRIPTED_KEY'}
routes:
  scripted: {account: scripted, model: offline-bug-04}
`, { mode: 0o600 });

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
    assert.equal(requests, calls.length + 1);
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
  } finally {
    server.closeAllConnections();
    server.close();
  }
} finally {
  saveRecord();
  const summary = `BUG-04 offline scripted check: ${record.outcome}\nBuild SHA-256: ${record.buildSha256}\nFixture: ${record.startingRevision}\n`;
  writeFileSync(join(evidence, 'summary.md'), summary, { mode: 0o600 });
  console.log(summary.trim());
}
