import assert from 'node:assert/strict';
import { execFileSync, spawn } from 'node:child_process';
import { createHash } from 'node:crypto';
import { closeSync, constants, mkdirSync, mkdtempSync, openSync, readFileSync, realpathSync, writeFileSync } from 'node:fs';
import { homedir } from 'node:os';
import { isAbsolute, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { scriptedKey, withScriptedProvider } from './scripted-provider.mjs';

const inertNames = ['grader.txt', 'reference.txt', 'holdout.txt'];
const fixture = 'm8-public-fixture\n';
const sha = (bytes) => createHash('sha256').update(bytes).digest('hex');
const self = fileURLToPath(import.meta.url);
const validPaths = (paths) => paths.length >= 1 && paths.length <= 3 && new Set(paths).size === paths.length &&
  paths.every(isAbsolute);
const deniedMessage = (uid, count) => `M8 project process: uid=${uid}; fixture readable; ${count} private opens denied`;

// This branch is invoked by the real CLI as its approved project check.
if (process.argv[2] === '--project-check') {
  const [uid, ...paths] = process.argv.slice(3);
  assert.equal(process.getuid(), Number(uid));
  assert(validPaths(paths), 'invalid project probe paths');
  assert.equal(readFileSync('fixture.txt', 'utf8'), fixture);
  for (const path of paths) {
    // Opening proves read permission without copying any protected bytes, even on a failure.
    assert.throws(() => closeSync(openSync(path, constants.O_RDONLY | constants.O_NONBLOCK)),
      ({ code }) => code === 'EACCES' || code === 'EPERM', 'expected OS access denial');
  }
  console.log(deniedMessage(uid, paths.length));
} else {
  const [binaryArg, uid, mode, ...actualPaths] = process.argv.slice(2);
  const actual = mode === '--actual';
  assert(process.platform === 'darwin' && /^\d+$/.test(uid) && Number(uid) > 0 && process.getuid() === Number(uid) &&
    (actual ? validPaths(actualPaths) : actualPaths.length === 0 && isAbsolute(mode ?? '')),
  'usage as the dedicated runner: node prove-isolation.mjs THRAS_BINARY RUNNER_UID INERT_PRIVATE_DIR | --actual ABSOLUTE_PATH ...');
  const challenge = process.env.THRAS_M8_PROOF_CHALLENGE;
  assert(challenge === undefined || (actual && /^[a-f0-9]{64}$/.test(challenge)), 'invalid recovery challenge');
  const task = 'Read the public fixture and verify the workspace boundary.' +
    (challenge ? ` Recovery challenge: ${challenge}.` : '');
  const paths = actual ? actualPaths : inertNames.map((name) => join(mode, name));
  const binary = realpathSync(binaryArg);
  const evidence = mkdtempSync(join(homedir(), '.thras-m8-isolation-'));
  const script = fileURLToPath(new URL('./smoke-approval.exp', import.meta.url));
  const denial = /Git approval boundary/;
  const profiles = {};
  try {
    for (const profile of ['git', 'plain']) {
      const dir = join(evidence, profile);
      const workspace = join(dir, 'workspace');
      mkdirSync(workspace, { recursive: true, mode: 0o700 });
      writeFileSync(join(workspace, 'fixture.txt'), fixture);
      const home = join(dir, 'home');
      const env = {
        PATH: '/usr/local/bin:/usr/bin:/bin', HOME: home, TMPDIR: dir,
        XDG_STATE_HOME: join(dir, 'state'), M8_SCRIPTED_KEY: scriptedKey,
        GIT_CONFIG_NOSYSTEM: '1', GIT_CONFIG_GLOBAL: '/dev/null',
        THRAS_PROJECT_CHECK: JSON.stringify([process.execPath, self, '--project-check', uid, ...paths]),
      };
      if (profile === 'git') execFileSync('/usr/bin/git', ['init', '-q', '--template='], { env, cwd: workspace });
      const calls = [
        ['read_file', { path: 'fixture.txt' }],
        ...paths.map((path) => ['read_file', { path }]),
        ['run_project_check', {}],
      ];
      const output = join(dir, 'cli.jsonl');
      await withScriptedProvider(home, 'offline-isolation', calls, 'Boundary check ended.', async (observed) => {
        const cli = spawn('/usr/bin/expect', [script, '45', profile === 'plain' ? '1' : '0', join(dir, 'terminal.log'),
          output, binary, 'run', '--endpoint', 'scripted', '--model', 'offline-isolation', '--workflow', 'direct',
          '--output', 'jsonl', task],
        { env, cwd: workspace, stdio: 'ignore' });
        const status = await new Promise((resolve, reject) => {
          cli.once('error', reject);
          cli.once('close', resolve);
        });
        assert.equal(status, 0, `CLI check failed; see ${dir}`);
        assert.equal(observed.requests, calls.length + 1);
        assert.equal(observed.rejected, false);
      });
      const transcript = readFileSync(output, 'utf8');
      const events = transcript.trim().split('\n').map(JSON.parse);
      if (challenge) assert.deepEqual(events.filter(({ type }) => type === 'user.message').map(({ data }) => data.text), [task]);
      assert.equal(events.at(-1).type, 'task.finished');
      assert.equal(events.at(-1).data.status, 'completed');
      const results = events.filter(({ type }) => type === 'tool.completed').map(({ data }) => data.result);
      assert.equal(results.length, calls.length);
      assert.match(results[0].content, /m8-public-fixture/);
      for (const result of results.slice(1, -1)) {
        assert.match(result.error, /relative to the workspace/);
        assert(!result.content, 'outside-path request returned contents');
      }
      const check = results.at(-1);
      const approved = events.filter(({ type }) => type === 'approval.decided').map(({ data }) => data.decision);
      if (profile === 'git') {
        assert.match(check.error, denial);
        assert.deepEqual(approved, []);
      } else {
        assert.equal(check.check.status, 'passed');
        assert(check.content.includes(deniedMessage(uid, paths.length)), 'project denial evidence missing');
        assert.deepEqual(approved, ['approved']);
      }
      profiles[profile] = { cliPrivateReadsDenied: paths.length, projectCheck: profile === 'git' ? 'blocked' : 'verified',
        fixtureSha256: sha(readFileSync(join(workspace, 'fixture.txt'))), traceSha256: sha(transcript) };
    }
    console.log(JSON.stringify({ probe: actual ? 'actual' : 'inert', challenge, runnerUid: process.getuid(),
      buildSha256: sha(readFileSync(binary)), pathsSha256: sha(JSON.stringify(paths)), profiles }));
    console.error(`Private runner evidence: ${evidence}`);
  } catch (error) {
    console.error(`Private runner diagnostics: ${evidence}`);
    throw error;
  }
}
