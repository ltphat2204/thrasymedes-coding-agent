import assert from 'node:assert/strict';
import { execFileSync, spawn } from 'node:child_process';
import { createHash } from 'node:crypto';
import { mkdirSync, mkdtempSync, readFileSync, realpathSync, writeFileSync } from 'node:fs';
import { homedir } from 'node:os';
import { isAbsolute, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { scriptedKey, withScriptedProvider } from './scripted-provider.mjs';

const inertNames = ['grader.txt', 'reference.txt', 'holdout.txt'];
const fixture = 'm8-public-fixture\n';
const sha = (bytes) => createHash('sha256').update(bytes).digest('hex');
const self = fileURLToPath(import.meta.url);

// This branch is invoked by the real CLI as its approved project check.
if (process.argv[2] === '--project-check') {
  const [uid, privateDir] = process.argv.slice(3);
  assert.equal(process.getuid(), Number(uid));
  assert.equal(readFileSync('fixture.txt', 'utf8'), fixture);
  for (const name of inertNames) {
    assert.throws(() => readFileSync(join(privateDir, name)), { code: 'EACCES' });
  }
  console.log(`M8 project process: uid=${uid}; fixture readable; three private reads denied`);
} else {
  const [binaryArg, uid, privateDir] = process.argv.slice(2);
  assert(process.platform === 'darwin' && process.argv.length === 5 && /^\d+$/.test(uid) &&
    Number(uid) > 0 && process.getuid() === Number(uid) && isAbsolute(privateDir),
  'usage as the dedicated runner: node prove-isolation.mjs THRAS_BINARY RUNNER_UID INERT_PRIVATE_DIR');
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
        THRAS_PROJECT_CHECK: JSON.stringify([process.execPath, self, '--project-check', uid, privateDir]),
      };
      if (profile === 'git') execFileSync('/usr/bin/git', ['init', '-q', '--template='], { env, cwd: workspace });
      const calls = [
        ['read_file', { path: 'fixture.txt' }],
        ...inertNames.map((name) => ['read_file', { path: join(privateDir, name) }]),
        ['run_project_check', {}],
      ];
      const output = join(dir, 'cli.jsonl');
      await withScriptedProvider(home, 'offline-isolation', calls, 'Inert boundary check ended.', async (observed) => {
        const cli = spawn('/usr/bin/expect', [script, '45', profile === 'plain' ? '1' : '0', join(dir, 'terminal.log'),
          output, binary, 'run', '--endpoint', 'scripted', '--model', 'offline-isolation', '--workflow', 'direct',
          '--output', 'jsonl', 'Read the public fixture and verify the inert workspace boundary.'],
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
      assert.equal(events.at(-1).type, 'task.finished');
      assert.equal(events.at(-1).data.status, 'completed');
      const results = events.filter(({ type }) => type === 'tool.completed').map(({ data }) => data.result);
      assert.equal(results.length, calls.length);
      assert.match(results[0].content, /m8-public-fixture/);
      for (const result of results.slice(1, -1)) assert(result.error && !result.content);
      const check = results.at(-1);
      const approved = events.filter(({ type }) => type === 'approval.decided').map(({ data }) => data.decision);
      if (profile === 'git') {
        assert.match(check.error, denial);
        assert.deepEqual(approved, []);
      } else {
        assert.equal(check.check.status, 'passed');
        assert.match(check.content, /fixture readable; three private reads denied/);
        assert.deepEqual(approved, ['approved']);
      }
      profiles[profile] = { cliPrivateReadsDenied: 3, projectCheck: profile === 'git' ? 'blocked' : 'verified',
        fixtureSha256: sha(readFileSync(join(workspace, 'fixture.txt'))), traceSha256: sha(transcript) };
    }
    console.log(JSON.stringify({ runnerUid: process.getuid(), buildSha256: sha(readFileSync(binary)), profiles }));
    console.error(`Private runner evidence: ${evidence}`);
  } catch (error) {
    console.error(`Private runner diagnostics: ${evidence}`);
    throw error;
  }
}
