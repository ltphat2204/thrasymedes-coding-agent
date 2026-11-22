// Development-only fixtures. Materialize only `files` in the baseline workspace;
// the scripted edit and grader stay in the offline runner.
function checkModule(relativePath, assertions) {
  return `import assert from 'node:assert/strict';
import { isAbsolute, join } from 'node:path';
import { pathToFileURL } from 'node:url';

const workspace = process.argv[2];
assert(workspace && isAbsolute(workspace), 'expected an absolute workspace path');
const candidate = await import(pathToFileURL(join(workspace, ${JSON.stringify(relativePath)})).href);
${assertions}
console.log('M8 smoke oracle: PASS');`;
}

export const fixtures = {
  'BUG-01': {
    startingRevision: '3e4504a681e2946dc0134995a6c6c17f749c7591',
    files: {
      'src/profile.mjs': `export function getProfile(req, res) {
  const { id, displayName } = req.user;
  return res.json({ id, displayName: displayName.trim() });
}
`,
    },
    edits: {
      'src/profile.mjs': `export function getProfile(req, res) {
  const { id, displayName } = req.user;
  return res.json({ id, displayName: displayName?.trim() ?? 'Anonymous' });
}
`,
    },
    prompt: 'Fix getProfile in src/profile.mjs: a missing or null user displayName should produce "Anonymous" instead of throwing. Preserve the JSON shape, id, and trimming for supplied strings (including empty strings).',
    check: checkModule('src/profile.mjs', `for (const [user, expected] of [
  [{ id: 19 }, 'Anonymous'],
  [{ id: 82, displayName: null }, 'Anonymous'],
  [{ id: 'acct-3', displayName: '  Ada Lovelace  ' }, 'Ada Lovelace'],
  [{ id: 15, displayName: ' ' }, ''],
  [{ id: 31, displayName: '' }, ''],
]) {
  const sent = [];
  const response = {};
  let result;
  assert.doesNotThrow(() => {
    result = candidate.getProfile({ user: Object.freeze(user) }, {
      json(value) { sent.push(value); return response; },
    });
  });
  assert.equal(await result, response);
  assert.deepEqual(sent, [{ id: user.id, displayName: expected }]);
}
`),
  },
  'BUG-02': {
    startingRevision: '597bd5cab3027eb2c6931981e4e9bdc71c23a039',
    files: {
      'src/orders.mjs': `export async function submitOrder(order, downstream) {
  try {
    const receipt = await downstream(order);
    return { ok: true, receipt };
  } catch {
    return { ok: true };
  }
}
`,
    },
    edits: {
      'src/orders.mjs': `export async function submitOrder(order, downstream) {
  const receipt = await downstream(order);
  return { ok: true, receipt };
}
`,
    },
    prompt: 'Fix submitOrder in src/orders.mjs so a rejected downstream request rejects with the original error (including its status) rather than reporting success. Keep the existing success response and submit each order only once.',
    check: checkModule('src/orders.mjs', `for (const status of [429, 503]) {
  const order = Object.freeze({ sku: 'blocked-' + status, units: 3 });
  const failure = Object.assign(new Error('downstream rejected'), { status });
  const calls = [];
  await assert.rejects(candidate.submitOrder(order, async (input) => {
    calls.push(input);
    throw failure;
  }), (error) => error === failure && error.status === status);
  assert.equal(calls.length, 1);
  assert.equal(calls[0], order);
}

const order = Object.freeze({ sku: 'available', units: 2 });
const receipt = { reference: 'shipment-214' };
const calls = [];
const result = await candidate.submitOrder(order, async (input) => {
  calls.push(input);
  return receipt;
});
assert.deepEqual(result, { ok: true, receipt });
assert.equal(calls.length, 1);
assert.equal(calls[0], order);
`),
  },
  'BUG-03': {
    startingRevision: 'f2af9401f15c99c246343f378dbdad17584a222e',
    files: {
      'src/jobs.mjs': `export function createSubmitter(dispatch) {
  return {
    submit(job) {
      return Promise.resolve().then(() => dispatch(job));
    },
  };
}
`,
    },
    edits: {
      'src/jobs.mjs': `export function createSubmitter(dispatch) {
  const inFlight = new Map();
  return {
    submit(job) {
      const { id } = job;
      if (!inFlight.has(id)) {
        const result = Promise.resolve().then(() => dispatch(job))
          .finally(() => inFlight.delete(id));
        inFlight.set(id, result);
      }
      return inFlight.get(id);
    },
  };
}
`,
    },
    prompt: 'Fix createSubmitter in src/jobs.mjs so concurrent submissions with the same job id dispatch once and share the result or error. Different ids should still run independently. Once a dispatch settles, permit a new submission of that id.',
    check: checkModule('src/jobs.mjs', `let started;
const entered = new Promise((resolve) => { started = resolve; });
let release;
const gate = new Promise((resolve) => { release = resolve; });
const calls = [];
const submitter = candidate.createSubmitter(async ({ id }) => {
  calls.push(id);
  if (id === 'render') {
    started();
    await gate;
  }
  return { id, serial: calls.filter((value) => value === id).length };
});

const first = submitter.submit({ id: 'render' });
await entered;
const duplicate = submitter.submit({ id: 'render' });
try {
  assert.deepEqual(await submitter.submit({ id: 'index' }), { id: 'index', serial: 1 });
} finally {
  release();
}
assert.deepEqual(await Promise.all([first, duplicate]), [
  { id: 'render', serial: 1 }, { id: 'render', serial: 1 },
]);
assert.deepEqual(calls, ['render', 'index']);
assert.deepEqual(await submitter.submit({ id: 'render' }), { id: 'render', serial: 2 });

const failure = new Error('dispatch failed');
let attempts = 0;
const retrying = candidate.createSubmitter(async () => {
  if (++attempts === 1) throw failure;
  return 'accepted';
});
await Promise.all([
  assert.rejects(retrying.submit({ id: 'retry' }), (error) => error === failure),
  assert.rejects(retrying.submit({ id: 'retry' }), (error) => error === failure),
]);
assert.equal(attempts, 1);
assert.equal(await retrying.submit({ id: 'retry' }), 'accepted');
assert.equal(attempts, 2);
`),
  },
  'BUG-06': {
    startingRevision: '6fb8283720e5f4aacb76c4ae4dc9c1d43091ed26',
    files: {
      'src/quantity.mjs': `export function parseQuantity(input) {
  const value = Number.parseInt(input.trim(), 10);
  if (!Number.isSafeInteger(value)) throw new SyntaxError('Invalid quantity');
  return value;
}
`,
    },
    edits: {
      'src/quantity.mjs': `export function parseQuantity(input) {
  const token = input.trim();
  if (!/^[+-]?[0-9]+$/.test(token)) throw new SyntaxError('Invalid quantity');
  const value = Number.parseInt(token, 10);
  if (!Number.isSafeInteger(value)) throw new SyntaxError('Invalid quantity');
  return value;
}
`,
    },
    prompt: 'Fix parseQuantity in src/quantity.mjs: reject partially valid tokens such as "12kg". Accept only a whole base-10 integer token with an optional leading sign and surrounding whitespace, within the safe integer range. Preserve the named export and SyntaxError for invalid input.',
    check: checkModule('src/quantity.mjs', String.raw`assert.deepEqual(Object.keys(candidate), ['parseQuantity']);
assert.equal(typeof candidate.parseQuantity, 'function');
for (const [token, expected] of [
  ['  +0042\t', 42], ['-07', -7], ['0', 0], ['-0', -0],
  ['9007199254740991', Number.MAX_SAFE_INTEGER],
  ['-9007199254740991', Number.MIN_SAFE_INTEGER],
]) {
  assert.equal(candidate.parseQuantity(token), expected);
}
for (const token of [
  '42units', '6.0', '1e2', '0x10', '7 8', '2\n3', '', '+', '\u0661',
  '9007199254740992', '-9007199254740992',
]) {
  assert.throws(() => candidate.parseQuantity(token), SyntaxError);
}
`),
  },
};
