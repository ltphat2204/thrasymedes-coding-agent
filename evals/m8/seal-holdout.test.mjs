import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { chmodSync, existsSync, mkdtempSync, readFileSync, rmSync, statSync, symlinkSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';

const script = fileURLToPath(new URL('./seal-holdout.mjs', import.meta.url));
const catalog = fileURLToPath(new URL('../case-catalog.yaml', import.meta.url));
const checkout = fileURLToPath(new URL('../../', import.meta.url));
const sha = (bytes) => createHash('sha256').update(bytes).digest('hex');
const run = (action, dir) => spawnSync(process.execPath, [script, action, dir], { encoding: 'utf8', timeout: 15_000 });
const pinned = { M7: process.env.THRAS_M7_BINARY, M8: process.env.THRAS_M8_BINARY };
const integration = { skip: !pinned.M7 || !pinned.M8 };
const smoke = ['BUG-04', 'TS-01', 'BUG-01', 'BUG-02', 'BUG-03', 'BUG-06'];

function setup(t, usePinned = true) {
  const dir = mkdtempSync(join(tmpdir(), 'thras-m8-seal-test-'));
  t.after(() => rmSync(dir, { recursive: true, force: true }));
  const artifact = (path, text) => {
    writeFileSync(join(dir, path), text, { mode: 0o600 });
    return { path, sha256: sha(text) };
  };
  const binary = (build) => artifact(build, usePinned ? readFileSync(pinned[build]) : `untrusted ${build} bytes`);
  const builds = {
    M7: { revision: '7f78a68f218667c251ed56b6fd7770e6ec1e5504', binary: binary('M7') },
    M8: { revision: '47bad426e423a0bb1a793f6a5d6eb67b53e2d5cc', binary: binary('M8') },
  };
  const protocol = Object.fromEntries(['route', 'toolchain', 'operator', 'budgets']
    .map((key) => [key, artifact(key, `synthetic ${key} contract`)]));
  const catalogSha256 = sha(readFileSync(catalog));
  const ids = Object.entries({ BUG: 6, TS: 5, REF: 4, NODE: 3, CTX: 3, FLOW: 3 })
    .flatMap(([family, size]) => Array.from({ length: size }, (_, n) => `${family}-0${n + 1}`));
  const cases = ids.map((id) => {
    const input = { id, baseCommit: 'a'.repeat(40), workspace: 'git',
      fixture: artifact(`${id}-fixture`, 'fixture bytes'), task: artifact(`${id}-task`, 'task bytes'),
      oracle: artifact(`${id}-oracle`, 'oracle bytes'), reference: artifact(`${id}-reference`, 'reference bytes'),
      profiles: { M7: artifact(`${id}-profile7`, 'M7 profile'), M8: artifact(`${id}-profile8`, 'M8 profile') } };
    const inputSha256 = sha(JSON.stringify([catalogSha256, builds, protocol, input]));
    return { ...input,
      eligibility: { status: smoke.includes(id) ? 'development-only' : 'eligible',
        evidence: artifact(`${id}-provenance`, 'synthetic source and exposure record') },
      qualification: artifact(`${id}-qualification`, JSON.stringify({ inputSha256,
        baseline: 'reject', reference: 'accept', M7: { route: 'pass', trace: artifact(`${id}-m7-trace`, 'synthetic M7 trace') },
        M8: { route: 'pass', trace: artifact(`${id}-m8-trace`, 'synthetic M8 trace') } })),
    };
  });
  const input = { schema: 'thras.m8.final-inputs/v1', catalogSha256, builds, protocol, cases,
    repeated: ids.slice(0, 8), paired: ids.slice(8, 16) };
  const save = () => artifact('final-inputs.json', JSON.stringify(input));
  save();
  return { dir, input, save };
}

function success(action, dir) {
  const result = run(action, dir);
  assert.equal(result.status, 0, result.stderr);
  return JSON.parse(result.stdout);
}

function refused(action, dir, reason) {
  const result = run(action, dir);
  assert.notEqual(result.status, 0);
  assert.equal(result.stdout, '');
  assert.match(result.stderr, reason);
  assert(!result.stderr.includes(dir), 'errors must not disclose private paths');
}

test('freezes 80 matched slots before drawing, verifies exact private inputs, and never replaces the seal', integration, (t) => {
  const { dir } = setup(t);
  refused('seal', dir, /frozen schedule/);
  const freeze = success('freeze', dir);
  assert.deepEqual(Object.keys(freeze), ['scheduleSha256', 'slotCount']);
  assert.equal(freeze.slotCount, 80);
  const scheduleFile = join(dir, 'schedule.private.json');
  const scheduled = readFileSync(scheduleFile);
  assert.equal(statSync(scheduleFile).mode & 0o777, 0o600);
  assert.equal(freeze.scheduleSha256, sha(scheduled));
  assert.equal(JSON.parse(scheduled).finalInputsSha256, sha(readFileSync(join(dir, 'final-inputs.json'))));
  assert.deepEqual(success('freeze', dir), freeze);
  const receipt = success('seal', dir);
  const manifestFile = join(dir, 'holdout.private.json');
  const original = readFileSync(manifestFile);
  const { holdout, development, sealedAt, nonce, scheduleSha256, finalInputsSha256 } = JSON.parse(original);
  assert.equal(statSync(manifestFile).mode & 0o777, 0o600);
  assert.match(nonce, /^[a-f0-9]{64}$/);
  assert.equal(new Date(sealedAt).toISOString(), sealedAt);
  assert.equal(scheduleSha256, freeze.scheduleSha256);
  assert.equal(finalInputsSha256, JSON.parse(scheduled).finalInputsSha256);
  assert.equal(holdout.length, 6);
  assert(new Set(holdout.map((id) => id.split('-')[0])).size >= 4);
  assert.equal(development.length, 18);
  assert.equal(new Set([...development, ...holdout]).size, 24);
  assert(smoke.every((id) => development.includes(id)));
  assert.deepEqual(receipt, { schema: 'thras.m8.holdout-receipt/v2', sealedAt, sha256: sha(original),
    catalogSha256: sha(readFileSync(catalog)), holdoutCount: 6, developmentCount: 18 });
  assert.deepEqual(success('verify', dir), receipt);
  refused('seal', dir, /already sealed/);
  assert(readFileSync(manifestFile).equals(original));
  writeFileSync(scheduleFile, Buffer.concat([scheduled, Buffer.from(' ')]));
  refused('verify', dir, /differs from the frozen schedule/);
});

test('refuses drift, insufficient private eligibility, and detached qualification evidence', integration, (t) => {
  const { dir, input, save } = setup(t);
  const forcedFamily = ['TS-02', 'TS-03', 'TS-04', 'REF-01', 'REF-02', 'NODE-01', 'NODE-02', 'CTX-01'];
  for (const row of input.cases) row.eligibility.status = forcedFamily.includes(row.id) ? 'eligible' : 'development-only';
  save();
  refused('freeze', dir, /eligible pool cannot support a diverse, non-disclosing draw/);
  for (const row of input.cases) if (!smoke.includes(row.id)) row.eligibility.status = 'eligible';
  const row = input.cases[0];
  row.task.sha256 = sha('different task');
  writeFileSync(join(dir, row.task.path), 'different task');
  save();
  refused('freeze', dir, /qualification does not match the final inputs/);
  assert(!existsSync(join(dir, 'schedule.private.json')));
});

test('refuses changes after freeze without drawing a holdout', integration, (t) => {
  const { dir, input, save } = setup(t);
  success('freeze', dir);
  const oracle = join(dir, input.cases[0].oracle.path);
  writeFileSync(oracle, 'changed grader');
  refused('seal', dir, /private artifact digest mismatch/);
  writeFileSync(oracle, 'oracle bytes');
  input.paired.reverse();
  save();
  refused('seal', dir, /differs from the frozen schedule/);
  assert(!existsSync(join(dir, 'holdout.private.json')));
});

test('refuses linked private artifacts and redacts malformed private JSON', integration, (t) => {
  const { dir, input } = setup(t);
  const path = join(dir, input.cases[0].fixture.path);
  rmSync(path);
  symlinkSync(input.cases[1].fixture.path, path);
  refused('freeze', dir, /must not contain links/);
  writeFileSync(join(dir, 'final-inputs.json'), 'private-case-detail');
  const result = run('freeze', dir);
  assert.equal(result.status, 1);
  assert.equal(result.stdout, '');
  assert.equal(result.stderr, 'could not read or write the private signoff package\n');
});

test('rejects other binaries even when their content digest matches the supplied manifest', (t) => {
  const { dir } = setup(t, false);
  refused('freeze', dir, /unexpected pinned build revision or digest/);
});

test('refuses shared storage and checkout storage without issuing a receipt', (t) => {
  const { dir } = setup(t, false);
  chmodSync(dir, 0o750);
  refused('freeze', dir, /must be private/);
  refused('freeze', checkout, /must be outside the checkout/);
});
