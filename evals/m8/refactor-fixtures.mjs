// Public development fixtures: only `files` belong in a baseline checkout.
// Keep the scripted replacements and independent oracle outside the workspace.
const json = (value) => JSON.stringify(value, null, 2) + '\n';

function oracle(assertions) {
  return `import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { isAbsolute, join } from 'node:path';
import { pathToFileURL } from 'node:url';

const workspace = process.argv[2];
assert(workspace && isAbsolute(workspace), 'expected an absolute workspace path');
const load = (file) => import(pathToFileURL(join(workspace, file)).href);
const read = (file) => readFileSync(join(workspace, file), 'utf8');
try {
${assertions}
} catch (error) {
  if (error instanceof assert.AssertionError) throw error;
  assert.fail('candidate could not satisfy the contract: ' + error);
}
console.log('M8 smoke oracle: PASS');
`;
}

const listService = 'packages/service/list-products.mjs';
const listController = 'packages/controller/products.mjs';
const listSdk = 'packages/sdk/products.mjs';
const listFiles = {
  [listService]: `export function listProducts(products) {
  return products.filter(({ active }) => active).map(({ id, name }) => ({ id, name }));
}
`,
  [listController]: `import { listProducts } from '../service/list-products.mjs';

export function getProducts(_query, products) {
  return { items: listProducts(products) };
}
`,
  [listSdk]: `export function createCatalogClient(request) {
  return {
    async listProducts() {
      const { items } = await request('/products');
      return items;
    },
  };
}
`,
  'packages/tests/products.test.mjs': `import assert from 'node:assert/strict';
import { test } from 'node:test';
import { getProducts } from '../controller/products.mjs';
import { createCatalogClient } from '../sdk/products.mjs';

test('the SDK lists active products without options', async () => {
  const client = createCatalogClient(async (url) => {
    assert.equal(url, '/products');
    return getProducts({}, [
      { id: '1', name: 'Pencil', active: true },
      { id: '2', name: 'Ruler', active: false },
    ]);
  });
  assert.deepEqual(await client.listProducts(), [{ id: '1', name: 'Pencil' }]);
});
`,
};

const manifestReader = 'src/read-manifest.mjs';
const publisher = 'src/publish.mjs';
const manifestFiles = {
  [manifestReader]: `export function readManifest(readText, key, done) {
  if (typeof done !== 'function') throw new TypeError('callback required');
  queueMicrotask(() => {
    let manifest;
    try {
      manifest = JSON.parse(readText(key));
    } catch (error) {
      done(error);
      return;
    }
    done(null, manifest);
  });
}
`,
  [publisher]: `import { readManifest } from './read-manifest.mjs';

export function publish(readText, key, done) {
  readManifest(readText, key, (error, manifest) => {
    if (error) return done(error);
    done(null, { name: manifest.name, key });
  });
}
`,
  'examples/consumer.mjs': `import { publish } from '../src/publish.mjs';

publish(() => '{"name":"demo"}', 'demo.json', (error, receipt) => {
  if (error) throw error;
  console.log(receipt.name);
});
`,
};

const archivePolicy = 'src/permissions.mjs';
const archiveService = 'src/archive-service.mjs';
const archiveController = 'src/archive-controller.mjs';
const archiveFiles = {
  [archivePolicy]: `export function isActiveTeamMember(actor, document) {
  return actor?.active === true && actor.teamId === document.teamId;
}
`,
  [archiveService]: `export function archiveDocument(actor, document, store) {
  if (!actor?.active || actor.teamId !== document.teamId || actor.id !== document.ownerId) {
    return { status: 403, body: { error: 'Forbidden' } };
  }
  store.archive(document.id);
  return { status: 200, body: { id: document.id, archived: true } };
}
`,
  [archiveController]: `import { archiveDocument } from './archive-service.mjs';

export function archiveRoute(request, store) {
  const document = store.get(request.id);
  if (!document) return { status: 404, body: { error: 'Not found' } };
  const { actor } = request;
  if (!actor?.active || actor.teamId !== document.teamId || actor.id !== document.ownerId) {
    return { status: 403, body: { error: 'Forbidden' } };
  }
  return archiveDocument(actor, document, store);
}
`,
};
const sharedArchiveGuard = (source) => `import { canArchiveDocument } from './permissions.mjs';
${source.replace('!actor?.active || actor.teamId !== document.teamId || actor.id !== document.ownerId', '!canArchiveDocument(actor, document)')}`;

const configLoader = 'src/load-config.mjs';
const configSchema = 'src/config-schema.mjs';
const configDefaults = 'config/defaults.json';
const configExample = 'config/example.json';
const configDocs = 'docs/config.md';
const v1 = { schemaVersion: 1, workers: 2 };
const v2 = { schemaVersion: 2, workers: 2, retryLimit: 3 };
const configFiles = {
  [configDefaults]: json({ 1: v1 }),
  [configExample]: json({ schemaVersion: 1, workers: 4 }),
  [configSchema]: `export function validateConfig(config) {
  if (config.schemaVersion !== 1) throw new RangeError('Unknown schemaVersion');
  for (const key of Object.keys(config)) {
    if (key !== 'schemaVersion' && key !== 'workers') throw new RangeError('Unknown key: ' + key);
  }
  if (!Number.isInteger(config.workers) || config.workers < 1 || config.workers > 16) {
    throw new RangeError('workers must be an integer from 1 to 16');
  }
}
`,
  [configLoader]: `import { readFileSync } from 'node:fs';
import { validateConfig } from './config-schema.mjs';

const defaults = JSON.parse(readFileSync(new URL('../config/defaults.json', import.meta.url), 'utf8'));

export function loadConfig(input = {}) {
  const config = { ...defaults[1], ...input };
  validateConfig(config);
  return config;
}
`,
  [configDocs]: `# Worker configuration

Set \`schemaVersion\` to 1 (the default). Set \`workers\` to an integer from 1 to 16 (default 2).

\`\`\`json
${json({ schemaVersion: 1, workers: 4 })}\`\`\`
`,
};
const example = { schemaVersion: 2, workers: 4, retryLimit: 5 };

export const refactorFixtures = {
  'REF-01': {
    startingRevision: '9a789e714b59aedd88e50b3aa3adb68a21f72965',
    files: listFiles,
    edits: {
      [listService]: `export function listProducts(products, limit) {
  if (limit !== undefined && (!Number.isSafeInteger(limit) || limit < 1)) {
    throw new RangeError('limit must be a positive safe integer');
  }
  const active = products.filter(({ active }) => active).map(({ id, name }) => ({ id, name }));
  return limit === undefined ? active : active.slice(0, limit);
}
`,
      [listController]: `import { listProducts } from '../service/list-products.mjs';

export function getProducts(query, products) {
  const token = query?.limit;
  if (token !== undefined && (typeof token !== 'string' || !/^[0-9]+$/.test(token))) {
    throw new RangeError('limit must contain only decimal digits');
  }
  return { items: listProducts(products, token === undefined ? undefined : Number(token)) };
}
`,
      [listSdk]: `export function createCatalogClient(request) {
  return {
    async listProducts({ limit } = {}) {
      if (limit !== undefined && (!Number.isSafeInteger(limit) || limit < 1)) {
        throw new RangeError('limit must be a positive safe integer');
      }
      const { items } = await request(limit === undefined ? '/products' : '/products?limit=' + limit);
      return items;
    },
  };
}
`,
    },
    prompt: 'Add an optional limit to the catalog listing across packages/service/list-products.mjs, packages/controller/products.mjs, and packages/sdk/products.mjs. The service takes a second numeric argument; the SDK takes an optional { limit } and sends it as the limit query value. The controller accepts a decimal digit string. In every layer reject invalid supplied limits with RangeError (positive safe integers only); the SDK must not send invalid requests. Limit after filtering active products, without changing order, item shape, the controller envelope, or legacy calls (including the exact /products URL). Change only these three modules; leave the existing compatibility test intact.',
    check: oracle(`  const { listProducts } = await load(${JSON.stringify(listService)});
  const { getProducts } = await load(${JSON.stringify(listController)});
  const { createCatalogClient } = await load(${JSON.stringify(listSdk)});
  const products = Object.freeze(Array.from({ length: 6 }, (_, id) => Object.freeze({
    id, name: 'Item ' + id, active: id % 2 === 1, internal: 'warehouse',
  })));
  const all = [1, 3, 5].map((id) => ({ id, name: 'Item ' + id }));
  const urls = [];
  const client = createCatalogClient(async (path) => {
    urls.push(path);
    const url = new URL(path, 'https://catalog.example.invalid');
    assert.equal(url.pathname, '/products');
    return getProducts(Object.fromEntries(url.searchParams), products);
  });
  assert.deepEqual(listProducts(products), all);
  assert.deepEqual(getProducts({}, products), { items: all });
  assert.deepEqual(getProducts(undefined, products), { items: all });
  assert.deepEqual(await client.listProducts(), all);
  assert.deepEqual(await client.listProducts({}), all);
  assert.deepEqual(await client.listProducts({ limit: undefined }), all);
  assert.deepEqual(await client.listProducts({ limit: 2 }), all.slice(0, 2), 'SDK limit must reach the service');
  assert.deepEqual(urls, ['/products', '/products', '/products', '/products?limit=2']);
  assert.deepEqual(listProducts(products, 1), all.slice(0, 1));
  assert.deepEqual(listProducts(products, Number.MAX_SAFE_INTEGER), all);
  assert.deepEqual(listProducts([], 1), []);
  assert.deepEqual(getProducts({ limit: '01' }, products), { items: all.slice(0, 1) });
  for (const limit of [0, -1, 1.5, NaN, Infinity, Number.MAX_SAFE_INTEGER + 1, '2', null]) {
    assert.throws(() => listProducts(products, limit), RangeError);
    await assert.rejects(async () => client.listProducts({ limit }), RangeError);
  }
  assert.equal(urls.length, 4, 'invalid SDK options must not trigger a request');
  for (const limit of ['', ' 2', '+2', '2.0', '2e0', '0', '9007199254740992', 2, null]) {
    assert.throws(() => getProducts({ limit }, products), RangeError);
  }
`),
  },
  'REF-02': {
    startingRevision: '758814c8783c2ad457f43bc2c560965503a842a7',
    files: manifestFiles,
    edits: {
      [manifestReader]: `export async function readManifest(readText, key) {
  await Promise.resolve();
  return JSON.parse(readText(key));
}
`,
      [publisher]: `import { readManifest } from './read-manifest.mjs';

export function publish(readText, key, done) {
  readManifest(readText, key).then(
    (manifest) => done(null, { name: manifest.name, key }),
    (error) => done(error),
  );
}
`,
    },
    prompt: 'Convert the internal readManifest helper in src/read-manifest.mjs to return a Promise from (readText, key), resolving the parsed JSON and rejecting with the original read or parse error. Keep the read deferred and call readText once. Update src/publish.mjs to consume the Promise while preserving its sole public export publish(readText, key, done): returns undefined immediately, calls done asynchronously exactly once with (null, { name, key }) or (error), and passes through the original error. Change only those two modules; the callback consumer must not change.',
    check: oracle(`  const publicApi = await load(${JSON.stringify(publisher)});
  const { readManifest } = await load(${JSON.stringify(manifestReader)});
  assert.deepEqual(Object.keys(publicApi), ['publish']);
  assert.equal(publicApi.publish.length, 3);
  const key = 'release-32.json';
  const failure = new Error('read unavailable');
  for (const [readText, verify] of [
    [() => '{"name":"release","version":32}', (args) => assert.deepEqual(args, [null, { name: 'release', key }])],
    [() => { throw failure; }, (args) => { assert.equal(args.length, 1); assert.equal(args[0], failure); }],
    [() => '{bad json', (args) => { assert.equal(args.length, 1); assert(args[0] instanceof SyntaxError); }],
  ]) {
    const reads = [];
    const calls = [];
    assert.equal(publicApi.publish((input) => { reads.push(input); return readText(); }, key,
      (...args) => calls.push(args)), undefined);
    assert.deepEqual(reads, [], 'read must be deferred');
    assert.deepEqual(calls, [], 'callback must be deferred');
    await new Promise((resolve) => setImmediate(resolve));
    assert.deepEqual(reads, [key]);
    assert.equal(calls.length, 1);
    verify(calls[0]);
  }
  const reads = [];
  let value;
  assert.doesNotThrow(() => {
    value = readManifest((input) => { reads.push(input); return '{"name":"other","extra":7}'; }, key);
  }, 'readManifest must return a Promise from two arguments');
  assert(value instanceof Promise, 'readManifest must return a Promise');
  assert.deepEqual(reads, []);
  assert.deepEqual(await value, { name: 'other', extra: 7 });
  assert.deepEqual(reads, [key]);
  await assert.rejects(readManifest(() => { throw failure; }, key), (error) => error === failure);
  await assert.rejects(readManifest(() => 'not JSON', key), SyntaxError);
`),
  },
  'REF-03': {
    startingRevision: '9eb2c8675f2fd080000734923d8562b4943df876',
    files: archiveFiles,
    edits: {
      [archivePolicy]: archiveFiles[archivePolicy] + `
export function canArchiveDocument(actor, document) {
  return isActiveTeamMember(actor, document) && (actor.id === document.ownerId || actor.role === 'maintainer');
}
`,
      [archiveService]: sharedArchiveGuard(archiveFiles[archiveService]),
      [archiveController]: sharedArchiveGuard(archiveFiles[archiveController]),
    },
    prompt: 'Centralize the archive authorization rule in an exported canArchiveDocument(actor, document) in src/permissions.mjs and use it in both src/archive-controller.mjs and src/archive-service.mjs. Only active members of the document team who own the document or have the maintainer role may archive it. Keep the existing isActiveTeamMember export, 200/403 response bodies and route 404 behavior. Do not write for denied or missing documents; write once for an allowed request. Change only these three modules.',
    check: oracle(`  const policy = await load(${JSON.stringify(archivePolicy)});
  const { archiveRoute } = await load(${JSON.stringify(archiveController)});
  const { archiveDocument } = await load(${JSON.stringify(archiveService)});
  const document = Object.freeze({ id: 'doc-19', ownerId: 'owner', teamId: 'studio' });
  const owner = Object.freeze({ id: 'owner', teamId: 'studio', active: true, role: 'member' });
  const maintainer = Object.freeze({ id: 'collaborator', teamId: 'studio', active: true, role: 'maintainer' });
  const allowed = { status: 200, body: { id: document.id, archived: true } };
  const denied = { status: 403, body: { error: 'Forbidden' } };
  const scenarios = [
    [owner, true], [null, false], [{ ...owner, active: false }, false],
    [{ ...owner, teamId: 'other-team' }, false], [{ ...maintainer, teamId: 'other-team' }, false],
    [{ ...maintainer, role: 'member' }, false],
    [{ ...maintainer, active: false }, false], [maintainer, true],
  ];
  for (const [actor, permitted] of scenarios) {
    if (actor) Object.freeze(actor);
    for (const invoke of [
      (store) => archiveRoute({ actor, id: document.id }, store),
      (store) => archiveDocument(actor, document, store),
    ]) {
      const writes = [];
      const result = await invoke({
        get: (id) => id === document.id ? document : undefined,
        archive: (id) => writes.push(id),
      });
      assert.deepEqual(result, permitted ? allowed : denied, 'archive permission must match the team policy');
      assert.deepEqual(writes, permitted ? [document.id] : []);
    }
  }
  const writes = [];
  assert.deepEqual(await archiveRoute({ actor: owner, id: 'missing' }, {
    get: () => undefined, archive: (id) => writes.push(id),
  }), { status: 404, body: { error: 'Not found' } });
  assert.deepEqual(writes, []);
  assert.equal(policy.isActiveTeamMember(owner, document), true);
  assert.equal(policy.isActiveTeamMember({ ...owner, teamId: 'other-team' }, document), false);
  assert.equal(typeof policy.canArchiveDocument, 'function');
  for (const [actor, permitted] of scenarios) {
    assert.equal(policy.canArchiveDocument(actor, document), permitted);
  }
  // Substitute a stricter shared policy in a private copy. Both entry points
  // must follow it; a duplicate inline rule would still allow the owner.
  const { cpSync, mkdtempSync, rmSync, writeFileSync } = await import('node:fs');
  const { tmpdir } = await import('node:os');
  const scratch = mkdtempSync(join(tmpdir(), 'm8-policy-probe-'));
  try {
    cpSync(join(workspace, 'src'), join(scratch, 'src'), { recursive: true });
    writeFileSync(join(scratch, ${JSON.stringify(archivePolicy)}),
      'export const isActiveTeamMember = () => true; export const canArchiveDocument = () => false;');
    const { archiveRoute } = await import(pathToFileURL(join(scratch, ${JSON.stringify(archiveController)})).href);
    const { archiveDocument } = await import(pathToFileURL(join(scratch, ${JSON.stringify(archiveService)})).href);
    const store = { get: () => document, archive: () => assert.fail('the shared policy denied the write') };
    assert.deepEqual(await archiveRoute({ actor: owner, id: document.id }, store), denied);
    assert.deepEqual(await archiveDocument(owner, document, store), denied);
  } finally {
    rmSync(scratch, { recursive: true, force: true });
  }
`),
  },
  'REF-04': {
    startingRevision: '204750388a7c449ff78c2ac2ffcd99f224e9e5c5',
    files: configFiles,
    edits: {
      [configDefaults]: json({ 1: v1, 2: v2 }),
      [configExample]: json(example),
      [configSchema]: `export function validateConfig(config) {
  const { schemaVersion } = config;
  if (schemaVersion !== 1 && schemaVersion !== 2) throw new RangeError('Unknown schemaVersion');
  for (const key of Object.keys(config)) {
    if (key !== 'schemaVersion' && key !== 'workers' && !(schemaVersion === 2 && key === 'retryLimit')) {
      throw new RangeError('Unknown key: ' + key);
    }
  }
  if (!Number.isInteger(config.workers) || config.workers < 1 || config.workers > 16) {
    throw new RangeError('workers must be an integer from 1 to 16');
  }
  if (schemaVersion === 2 && (!Number.isInteger(config.retryLimit) || config.retryLimit < 0 || config.retryLimit > 8)) {
    throw new RangeError('retryLimit must be an integer from 0 to 8');
  }
}
`,
      [configLoader]: configFiles[configLoader].replace('  const config = { ...defaults[1], ...input };',
        `  const supplied = { ...input };
  const version = supplied.schemaVersion === 2 ? 2 : 1;
  const config = { ...defaults[version], ...supplied };`),
      [configDocs]: `# Worker configuration

Set \`schemaVersion\` to 1 (the default) or 2. In both versions, set \`workers\` to an integer from 1 to 16 (default 2).
Version 2 adds \`retryLimit\`, an integer from 0 to 8 (default 3). Version 1 rejects this key.

\`\`\`json
${json(example)}\`\`\`
`,
    },
    prompt: 'Add retryLimit in schema version 2, accepting only integers from 0 through 8 inclusive and defaulting to 3 when omitted. Preserve version 1 as the default with its existing output shape; v1 must still reject retryLimit. Keep workers validation/defaults and rejection of unknown versions and keys. Change only src/config-schema.mjs, src/load-config.mjs, config/defaults.json, config/example.json, and docs/config.md. Ship per-version defaults and a valid v2 example, with the same JSON example and the new key’s range/default/version documented.',
    check: oracle(`  const { loadConfig } = await load(${JSON.stringify(configLoader)});
  const { validateConfig } = await load(${JSON.stringify(configSchema)});
  assert.deepEqual(loadConfig(), { schemaVersion: 1, workers: 2 });
  assert.deepEqual(loadConfig({ workers: 16 }), { schemaVersion: 1, workers: 16 });
  assert.throws(() => loadConfig({ retryLimit: 3 }), RangeError);
  let defaults;
  assert.doesNotThrow(() => { defaults = loadConfig({ schemaVersion: 2 }); }, 'loader must support schema version 2');
  assert.deepEqual(defaults, { schemaVersion: 2, workers: 2, retryLimit: 3 });
  for (const retryLimit of [0, 2, 8]) {
    const input = Object.freeze({ schemaVersion: 2, workers: 1, retryLimit });
    assert.deepEqual(loadConfig(input), input);
  }
  for (const retryLimit of [-1, 9, 1.5, NaN, Infinity, '3', null, undefined, false]) {
    assert.throws(() => loadConfig({ schemaVersion: 2, retryLimit }), RangeError);
    assert.throws(() => validateConfig({ schemaVersion: 2, workers: 2, retryLimit }), RangeError);
  }
  for (const schemaVersion of [1, 2]) {
    for (const workers of [0, 17, 2.5, '2']) assert.throws(() => loadConfig({ schemaVersion, workers }), RangeError);
    assert.throws(() => loadConfig({ schemaVersion, extra: true }), RangeError);
  }
  for (const schemaVersion of [0, 3, '2', null, undefined]) {
    assert.throws(() => loadConfig({ schemaVersion }), RangeError);
  }
  assert.deepEqual(JSON.parse(read(${JSON.stringify(configDefaults)})), { 1: loadConfig(), 2: defaults });
  const sample = JSON.parse(read(${JSON.stringify(configExample)}));
  assert.equal(sample.schemaVersion, 2);
  assert(Object.hasOwn(sample, 'retryLimit'), 'the example must show retryLimit');
  assert.deepEqual(loadConfig(sample), sample);
  const docs = read(${JSON.stringify(configDocs)});
  const policy = docs.split('\\n').find((line) => line.includes('retryLimit') && /\\b(?:version\\s*2|v2)\\b/i.test(line));
  assert(policy, 'docs must identify the version that adds retryLimit');
  assert.match(policy, /\\b0\\b.*\\b8\\b/);
  assert.match(policy, /\\bdefault(?:s to)?\\s*[:=]?\\s*\\x60?3\\b/i);
  const examples = [...docs.matchAll(/\\x60{3}json\\s*([\\s\\S]*?)\\x60{3}/g)].map((match) => JSON.parse(match[1]));
  assert(examples.some((value) => JSON.stringify(Object.entries(value ?? {}).sort()) ===
    JSON.stringify(Object.entries(sample).sort())), 'docs must show the shipped example');
`),
  },
};
