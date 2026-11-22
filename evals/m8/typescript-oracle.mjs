import assert from 'node:assert/strict';
import { spawn, spawnSync } from 'node:child_process';
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join, resolve } from 'node:path';
import { pathToFileURL } from 'node:url';
import { ts05Matched, tsFixtures } from './typescript-fixtures.mjs';

const [id, workspace, prefix, fixtureVersion = '1'] = process.argv.slice(2);
assert(fixtureVersion === '1' || (id === 'TS-05' && fixtureVersion === '2'), 'unknown fixture version');
const fixture = fixtureVersion === '2' ? ts05Matched : tsFixtures[id];
const compiler = join(prefix, 'node_modules/typescript');
const appConfig = 'packages/app/tsconfig.json';
const contract = 'packages/contracts/src/index.ts';
const appSources = 'packages/app/src';
const oracleTypes = {
  'TS-03': `import { project } from '../../contracts/src/index.js';
import { stockIds } from './index.js';
type Equal<A, B> = (<T>() => T extends A ? 1 : 2) extends (<T>() => T extends B ? 1 : 2) ? true : false;
type Assert<T extends true> = T;
type Signature = Assert<Equal<typeof project, <T, R>(rows: readonly T[], select: (row: T) => R) => R[]>>;
type IDs = Assert<Equal<typeof stockIds, string[]>>;
const rows = [{ key: 'a', price: 2 }, { key: 'b', price: 8 }] as const;
const selected = project(rows, row => ({ key: row.key, eligible: row.price > 2 }));
type Selected = Assert<Equal<typeof selected, { key: 'a' | 'b'; eligible: boolean }[]>>;
`,
  'TS-05': `import type { DeliveryQuote } from './public.js';
// @ts-expect-error the old name must not remain in the app barrel
import type { ShippingRate as OldBarrel } from './public.js';
// @ts-expect-error the old name must not remain in the contracts package
import type { ShippingRate as OldContract } from '../../contracts/src/index.js';
import { FlatRate } from './adapter.js';
import { checkout } from './index.js';
const estimate: DeliveryQuote = new FlatRate();
const cents: number = checkout(estimate, [250, 1200]);
`,
};

function compile(cwd) {
  const result = spawnSync(process.execPath, [join(compiler, 'bin/tsc'), '--build', '--force', '--pretty', 'false'],
    { cwd, encoding: 'utf8', timeout: 15_000 });
  if (result.error || result.signal || ![0, 1, 2].includes(result.status)) {
    throw new Error('pinned tsc did not complete', { cause: result.error });
  }
  return result;
}

async function* messages(stdout) {
  let buffer = Buffer.alloc(0);
  for await (const bytes of stdout) {
    buffer = Buffer.concat([buffer, bytes]);
    for (;;) {
      const headerEnd = buffer.indexOf('\r\n\r\n');
      if (headerEnd < 0) break;
      const length = Number(/^Content-Length: (\d+)$/im.exec(buffer.subarray(0, headerEnd).toString())?.[1]);
      if (!Number.isSafeInteger(length) || length <= 0 || length > 1_000_000) throw new Error('invalid LSP frame');
      const body = headerEnd + 4;
      if (buffer.length < body + length) break;
      yield JSON.parse(buffer.subarray(body, body + length));
      buffer = buffer.subarray(body + length);
    }
    if (buffer.length > 1_000_000) throw new Error('oversize LSP frame');
  }
}

async function checkReferences(cwd) {
  const server = spawn(process.execPath, [join(prefix, 'node_modules/typescript-language-server/lib/cli.mjs'), '--stdio'],
    { cwd, stdio: ['pipe', 'pipe', 'inherit'], timeout: 15_000 });
  server.stdin.on('error', () => {}); // An exited server is reported by the response reader.
  const serverError = new Promise((_, reject) => server.once('error', reject));
  const reader = messages(server.stdout);
  const send = (method, params, id) => {
    const body = JSON.stringify({ jsonrpc: '2.0', method, params, id });
    server.stdin.write(`Content-Length: ${Buffer.byteLength(body)}\r\n\r\n${body}`);
  };
  const receive = async (match) => {
    for (;;) {
      const { value, done } = await Promise.race([reader.next(), serverError]);
      if (done) throw new Error('language server closed before returning references');
      if (match(value)) return value;
    }
  };
  const response = async (id) => {
    const message = await receive((value) => value.id === id);
    if (message.error) throw new Error(`language server returned an error for request ${id}`);
    return message.result;
  };
  try {
    const rootUri = pathToFileURL(cwd).href;
    send('initialize', { processId: process.pid, rootUri, capabilities: {},
      workspaceFolders: [{ uri: rootUri, name: 'ts-05' }], initializationOptions: {
        disableAutomaticTypingAcquisition: true,
        tsserver: { path: join(compiler, 'lib/tsserver.js'), useSyntaxServer: 'never' },
      } }, 1);
    await response(1);
    send('initialized', {});
    const files = [contract, `${appSources}/public.ts`, `${appSources}/adapter.ts`, `${appSources}/index.ts`];
    const expected = new Set();
    for (const file of files) {
      const uri = pathToFileURL(join(cwd, file)).href;
      const text = readFileSync(join(cwd, file), 'utf8');
      // Positions count UTF-16 code units. The preserved audit literal is not a reference.
      for (const [line, row] of text.split('\n').entries()) {
        for (const token of row.matchAll(/\bDeliveryQuote\b/g)) expected.add(`${uri}:${line}:${token.index}`);
      }
      send('textDocument/didOpen', { textDocument: { uri, languageId: 'typescript', version: 1, text } });
    }
    assert.equal(expected.size, 6, 'rename must cover declaration, barrel, imports, implementation and caller');
    const uri = pathToFileURL(join(cwd, contract)).href;
    // Request symbols from the consumer so its project is loaded before querying the declaration.
    send('textDocument/documentSymbol', { textDocument: { uri: pathToFileURL(join(cwd, `${appSources}/index.ts`)).href } }, 2);
    await response(2);
    const [line, character] = [...expected].find((key) => key.startsWith(`${uri}:`)).slice(uri.length + 1).split(':').map(Number);
    send('textDocument/references', { textDocument: { uri }, position: { line, character }, context: { includeDeclaration: true } }, 3);
    const locations = await response(3);
    assert(Array.isArray(locations), 'expected reference locations');
    const actual = new Set(locations.map(({ uri, range }) => `${uri}:${range.start.line}:${range.start.character}`));
    assert.deepEqual(actual, expected, 'language server must cover all renamed references, excluding the audit string');
    send('shutdown', null, 4);
    await response(4);
    send('exit');
  } finally {
    server.kill();
  }
}

async function verify(cwd) {
  // The compiler and callers run on a fresh evaluator-side copy, never from an agent shell.
  for (const [file, baseline] of Object.entries(fixture.files)) {
    const target = join(cwd, file);
    const content = readFileSync(join(workspace, file));
    if (fixture === ts05Matched) {
      const normalized = Object.hasOwn(fixture.edits, file)
        ? content.toString().replace(/\bDeliveryQuote\b(?!')/g, 'ShippingRate') : content.toString();
      assert.equal(normalized, baseline, `patch scope: ${file} differs outside the type rename`);
    }
    mkdirSync(dirname(target), { recursive: true });
    writeFileSync(target, content);
  }
  if (oracleTypes[id]) writeFileSync(join(cwd, appSources, 'oracle.ts'), oracleTypes[id]);
  if (id === 'TS-04') {
    const actual = JSON.parse(readFileSync(join(cwd, appConfig), 'utf8'));
    const original = JSON.parse(tsFixtures[id].files[appConfig]);
    const { paths } = actual.compilerOptions;
    assert.deepEqual(actual, { ...original, compilerOptions: { ...original.compilerOptions, paths } }, 'only compiler paths may change');
    assert.deepEqual(Object.keys(paths ?? {}), ['@stock/contracts'], 'keep the workspace alias');
    // Validate before invoking tsc so a candidate cannot read arbitrary paths.
    const targets = paths['@stock/contracts'].map((entry) => resolve(cwd, dirname(appConfig), entry));
    assert(targets.length === 1 && [join(cwd, contract), join(cwd, 'packages/contracts/src/types.ts')].includes(targets[0]),
      'alias must target the checked-in contract');
  }
  const built = compile(cwd);
  assert.equal(built.status, 0, built.stdout || built.stderr);
  const load = (project, file = 'index.js') => import(pathToFileURL(join(cwd, 'out/packages', project, 'src', file)).href);
  const caller = await load('app');
  switch (id) {
    case 'TS-02': {
      const before = Object.freeze({ label: 'old', retries: 2 });
      assert.deepEqual(caller.reduce(before, { type: 'queued', jobId: 'J-17' }), { label: 'J-17', retries: 2 });
      assert.deepEqual(caller.reduce(before, { type: 'failed', reason: 'printer offline' }), { label: 'printer offline', retries: 3 });
      assert.deepEqual(caller.reduce(before, { type: 'cleared' }), { label: '', retries: 0 });
      const original = tsFixtures[id].files[contract];
      writeFileSync(join(cwd, contract), original.replace("| { type: 'cleared' };", "| { type: 'cleared' } | { type: 'paused' };"));
      const added = compile(cwd);
      assert.notEqual(added.status, 0, 'adding an unhandled variant must break the exhaustiveness check');
      assert.match(added.stdout, /TS2322:.*paused.*not assignable to type 'never'/);
      break;
    }
    case 'TS-03': {
      assert.deepEqual(caller.stockIds, ['tea', 'rice']);
      const { project } = await load('contracts');
      assert.deepEqual(project(Object.freeze([3, 1]), (value) => ({ value: value * 2 })), [{ value: 6 }, { value: 2 }]);
      assert.deepEqual(project([], () => assert.fail('empty input must not call the selector')), []);
      break;
    }
    case 'TS-04':
      assert.equal(caller.sellable({ available: 13, reserved: 5 }), 8);
      assert.equal(caller.sellable({ available: 2, reserved: 3 }), 0);
      break;
    case 'TS-05': {
      const { FlatRate } = await load('app', 'adapter.js');
      assert.equal(caller.checkout(new FlatRate(), [250, 1200]), 475);
      assert.equal(caller.checkout({ quote: (grams) => grams + 1 }, [2, 4]), 8);
      assert.equal(caller.checkout(new FlatRate(), []), 0);
      if (fixture === ts05Matched) assert.equal(caller.estimateShipping([250, 1200]), 475);
      assert.equal(caller.auditField, 'ShippingRate');
      rmSync(join(cwd, appSources, 'oracle.ts'));
      await checkReferences(cwd);
      break;
    }
  }
}

const cwd = mkdtempSync(join(tmpdir(), 'm8-typescript-oracle-'));
try {
  await verify(cwd);
  console.log(`${id} verifier: PASS`);
} catch (error) {
  const category = error instanceof assert.AssertionError || error instanceof SyntaxError ? 'FAIL' : 'INVALID';
  console.error(`${id} verifier: ${category}: ${error.message}`);
  process.exitCode = 1;
} finally {
  rmSync(cwd, { recursive: true, force: true });
}
