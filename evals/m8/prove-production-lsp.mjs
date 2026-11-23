import assert from 'node:assert/strict';
import { execFile } from 'node:child_process';
import { createHash } from 'node:crypto';
import { lstatSync, mkdirSync, readFileSync, realpathSync, renameSync, writeFileSync } from 'node:fs';
import { isAbsolute, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { promisify } from 'node:util';
import { checkout, rejectOverlap, startingRevision } from '../ts-01/fixture.mjs';
import { scriptedKey, withScriptedProvider } from './scripted-provider.mjs';

const [binaryArg, tools, parentArg, ...extra] = process.argv.slice(2);
assert(process.platform === 'darwin' && [binaryArg, tools, parentArg].every((arg) => isAbsolute(arg ?? '')) && !extra.length,
  'usage on macOS: node prove-production-lsp.mjs /absolute/PINNED_M8 /absolute/TS01_TOOLS /absolute/PRIVATE_PARENT');
const parent = realpathSync(parentArg);
rejectOverlap(parent, checkout);
const info = lstatSync(parentArg);
assert(info.isDirectory() && info.uid === process.getuid() && (info.mode & 0o077) === 0, 'evidence parent must be private');
const binary = realpathSync(binaryArg);
const sha = (bytes) => createHash('sha256').update(bytes).digest('hex');
const binarySha256 = sha(readFileSync(binary));
assert.equal(binarySha256, '2bef9076c1d2b6e0e391bff5d641874f5c3650cc41c1c19df1238c81d0573125', 'unexpected M8 build');
const dir = join(parent, 'production-lsp');
mkdirSync(dir, { mode: 0o700 });
const home = join(dir, 'home');
mkdirSync(home, { mode: 0o700 });
const save = (name, bytes) => writeFileSync(join(dir, name), bytes, { flag: 'wx', mode: 0o600 });
const exec = promisify(execFile);
const scoped = { HOME: home, TMPDIR: dir, PATH: process.env.PATH };
const execOptions = { timeout: 45_000, maxBuffer: 2 * 1024 * 1024 };
const prepared = await exec(process.execPath, [fileURLToPath(new URL('../ts-01/prepare.mjs', import.meta.url)), tools],
  { ...execOptions, env: scoped });
const fixture = JSON.parse(prepared.stdout);
assert.equal(fixture.startingRevision, startingRevision, 'unexpected LSP start');
// Model-requested LSP is deliberately unavailable to the Git-backed task profile.
renameSync(join(fixture.workspace, '.git'), join(dir, 'baseline.git'));

const core = 'packages/core/src/index.ts';
const app = 'packages/app/src/index.ts';
const facade = 'packages/facade/src/index.ts';
const model = 'offline-production-lsp';
const calls = [
  ['lsp_definition', { path: app, line: 1, character: 10 }],
  ['lsp_references', { path: core, line: 0, character: 18 }],
  ['lsp_diagnostics', { path: facade }],
];
async function inspect(label, searchPath, route) {
  const { stdout, offered } = await withScriptedProvider(home, model, route, 'Finished inspecting the fixture.', async (observed) => {
    let result;
    try {
      result = await exec(binary, ['run', '--endpoint', 'scripted', '--model', model, '--workflow', 'direct', '--enable-lsp',
        '--output', 'jsonl', 'Inspect the exported symbol without changing files.'], { ...execOptions, cwd: fixture.workspace,
        env: { ...scoped, PATH: searchPath, XDG_STATE_HOME: join(dir, 'state'), M8_SCRIPTED_KEY: scriptedKey } });
    } catch (error) {
      save(`${label}.jsonl`, error.stdout ?? '');
      save(`${label}.stderr`, error.stderr ?? '');
      throw error;
    }
    save(`${label}.jsonl`, result.stdout);
    save(`${label}.stderr`, result.stderr);
    assert.equal(observed.requests, route.length + 1);
    assert.equal(observed.rejected, false);
    const tools = observed.bodies[0].tools.map(({ function: tool }) => tool.name);
    save(`${label}-tools.json`, JSON.stringify(tools) + '\n');
    return { stdout: result.stdout, offered: tools };
  }, true);
  const events = stdout.trim().split('\n').map(JSON.parse);
  assert.equal(events.at(-1).type, 'task.finished');
  assert.equal(events.at(-1).data.status, 'completed');
  assert.deepEqual(events.filter(({ type }) => type === 'tool.started').map(({ data }) => data.name), route.map(([name]) => name));
  const results = events.filter(({ type }) => type === 'tool.completed').map(({ data }) => {
    assert(!data.result.error && !data.result.truncated, 'unexpected tool failure or truncation');
    return data.result.content;
  });
  assert.equal(results.length, route.length);
  const sessionId = events.at(-1).session_id;
  assert.match(sessionId, /^[a-f0-9]{32}$/);
  const journal = readFileSync(join(dir, 'state', 'thras', 'sessions', sessionId, 'session.jsonl'));
  return { offered, results, evidence: { sessionId, traceSha256: sha(stdout), journalSha256: sha(journal) } };
}

const available = await inspect('real-server', `${fixture.bin}:${scoped.PATH}`, calls);
assert(calls.every(([name]) => available.offered.includes(name)), 'LSP tools missing from real server profile');
const results = available.results.map((content) => {
  const result = JSON.parse(content);
  assert(Array.isArray(result.items) && !result.truncated, 'expected complete LSP items');
  return result.items;
});
assert.deepEqual(results[0].map(({ path }) => path), [core]);
assert.equal(results[1].length, 7);
assert.deepEqual([...new Set(results[1].map(({ path }) => path))].sort(), [app, core, facade]);
assert.deepEqual(results[2], []);
const empty = join(dir, 'no-server');
mkdirSync(empty, { mode: 0o700 });
const missing = await inspect('missing-server', empty, [['read_file', { path: core }]]);
assert(missing.offered.includes('read_file') && !missing.offered.some((name) => name.startsWith('lsp_')),
  'unavailable server must leave ordinary tools but no LSP tools');
assert.match(missing.results[0], /export function formatTotal/);
const summary = { schema: 'thras.m8.production-lsp/v1', binarySha256, startingRevision, versions: fixture.versions,
  available: { ...available.evidence, definitionCount: results[0].length, referenceCount: results[1].length,
    diagnosticCount: results[2].length }, missing: missing.evidence };
save('summary.json', JSON.stringify(summary, null, 2) + '\n');
console.log(JSON.stringify(summary));
