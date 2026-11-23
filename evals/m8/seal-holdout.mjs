import assert from 'node:assert/strict';
import { createHash, randomBytes, randomInt, randomUUID } from 'node:crypto';
import { constants, existsSync, closeSync, fstatSync, linkSync, lstatSync, openSync, readFileSync, realpathSync,
  unlinkSync, writeFileSync } from 'node:fs';
import { isAbsolute, join, relative, sep } from 'node:path';
import { fileURLToPath } from 'node:url';
import { signoffSchedule } from './schedule.mjs';

const sha = (bytes) => createHash('sha256').update(bytes).digest('hex');
const digest = (value) => typeof value === 'string' && /^[a-f0-9]{64}$/.test(value);
const pinnedBuilds = {
  M7: { revision: '7f78a68f218667c251ed56b6fd7770e6ec1e5504',
    sha256: 'ae4a6f4e4abd36200c49296bfe7491cc07451255a9ab12d2403749751af715c7' },
  M8: { revision: '47bad426e423a0bb1a793f6a5d6eb67b53e2d5cc',
    sha256: '2bef9076c1d2b6e0e391bff5d641874f5c3650cc41c1c19df1238c81d0573125' },
};
const smoke = ['BUG-04', 'TS-01', 'BUG-01', 'BUG-02', 'BUG-03', 'BUG-06'];
const diversity = (ids) => new Set(ids.map((id) => id.split('-')[0])).size >= 4;
const json = (value) => JSON.stringify(value) + '\n';
const contains = (parent, child) => {
  const path = relative(parent, child);
  return !isAbsolute(path) && path !== '..' && !path.startsWith('..' + sep);
};

function createOnce(path, value) {
  const staging = path + '.' + randomUUID();
  writeFileSync(staging, value, { flag: 'wx', mode: 0o600 });
  try {
    linkSync(staging, path);
    return true;
  } catch (error) {
    if (error.code === 'EEXIST') return false;
    throw error;
  } finally {
    unlinkSync(staging);
  }
}

function readPrivate(output, name) {
  assert(typeof name === 'string' && name.split('/').every((part) => part && part !== '.' && part !== '..'),
    'invalid private artifact path');
  const path = join(output, name);
  assert(realpathSync.native(path) === path, 'private artifact path must not contain links');
  const fd = openSync(path, constants.O_RDONLY | constants.O_NOFOLLOW | constants.O_NONBLOCK);
  try {
    const info = fstatSync(fd);
    assert(info.isFile() && info.uid === process.getuid() && info.nlink === 1 && (info.mode & 0o077) === 0,
      'artifact must be private and owned by the custodian');
    return readFileSync(fd);
  } finally {
    closeSync(fd);
  }
}

function loadInputs(output) {
  const catalog = readFileSync(new URL('../case-catalog.yaml', import.meta.url));
  const catalogSha256 = sha(catalog);
  // shortcut: match this catalog's headings; use a YAML parser if its layout changes.
  const coding = catalog.toString('utf8').match(/^coding_cases:\n([\s\S]*?)^system_cases:$/m)?.[1] ?? '';
  const ids = [...coding.matchAll(/^- id: (.+)$/gm)].map(([, id]) => id);
  const families = { BUG: 6, TS: 5, REF: 4, NODE: 3, CTX: 3, FLOW: 3 };
  assert(ids.length === 24 && new Set(ids).size === 24 && smoke.every((id) => ids.includes(id)),
    'unexpected coding catalog roster');
  for (const [family, count] of Object.entries(families)) {
    assert(ids.filter((id) => new RegExp(`^${family}-[0-9]{2}$`).test(id)).length === count,
      'unexpected coding catalog family size');
  }

  const bytes = readPrivate(output, 'final-inputs.json');
  const { schema, catalogSha256: boundCatalog, builds, protocol, cases, repeated, paired } = JSON.parse(bytes);
  assert(schema === 'thras.m8.final-inputs/v1' && boundCatalog === catalogSha256, 'final inputs do not bind this catalog');
  assert(Array.isArray(cases) && cases.length === 24, 'final inputs must contain 24 cases');
  const caseIds = cases.map(({ id }) => id);
  const slots = signoffSchedule(caseIds, repeated, paired);
  assert(caseIds.every((id) => ids.includes(id)), 'final case IDs differ from the catalog');

  const artifact = (ref) => {
    assert(digest(ref?.sha256), 'invalid private artifact digest');
    const data = readPrivate(output, ref.path);
    assert(sha(data) === ref.sha256, 'private artifact digest mismatch');
    return data;
  };
  for (const [build, { revision, sha256 }] of Object.entries(pinnedBuilds)) {
    const entry = builds?.[build];
    assert(entry?.revision === revision && entry.binary?.sha256 === sha256, 'unexpected pinned build revision or digest');
    artifact(entry.binary);
  }
  for (const key of ['route', 'toolchain', 'operator', 'budgets']) artifact(protocol?.[key]);
  const eligible = [];
  for (const { id, baseCommit, workspace, fixture, task, oracle, reference, profiles, eligibility, qualification } of cases) {
    assert(typeof baseCommit === 'string' && /^[a-f0-9]{40}$/.test(baseCommit) && ['git', 'plain'].includes(workspace),
      'invalid pinned case or workspace');
    for (const ref of [fixture, task, oracle, reference, profiles?.M7, profiles?.M8, eligibility?.evidence]) artifact(ref);
    assert(['eligible', 'development-only'].includes(eligibility.status), 'missing private eligibility disposition');
    if (eligibility.status === 'eligible') {
      assert(!smoke.includes(id), 'development smoke is not eligible for the holdout');
      eligible.push(id);
    }
    const input = { id, baseCommit, workspace, fixture, task, oracle, reference, profiles };
    const proof = JSON.parse(artifact(qualification));
    assert(proof.inputSha256 === sha(JSON.stringify([catalogSha256, builds, protocol, input])),
      'qualification does not match the final inputs');
    assert(proof.baseline === 'reject' && proof.reference === 'accept', 'missing oracle calibration');
    for (const build of Object.keys(pinnedBuilds)) {
      assert(proof[build]?.route === 'pass', 'missing passing qualification on a pinned build');
      artifact(proof[build].trace);
    }
  }
  // A diverse draw must remain possible without any one case, so no eligible ID is forced.
  assert(eligible.length >= 7 && eligible.every((id) => diversity(eligible.filter((other) => other !== id))),
    'eligible pool cannot support a diverse, non-disclosing draw');
  const finalInputsSha256 = sha(bytes);
  const schedule = json({ schema: 'thras.m8.signoff-schedule/v1', finalInputsSha256, slots });
  return { catalogSha256, finalInputsSha256, schedule, slotCount: slots.length, caseIds, eligible };
}

function main() {
  const [action, outputArg, ...extra] = process.argv.slice(2);
  assert(['freeze', 'seal', 'verify'].includes(action) && isAbsolute(outputArg ?? '') && extra.length === 0,
    'usage: node seal-holdout.mjs freeze|seal|verify /absolute/private-directory');
  const output = realpathSync.native(outputArg);
  const checkout = realpathSync.native(fileURLToPath(new URL('../../', import.meta.url)));
  assert(!contains(checkout, output) && !contains(output, checkout), 'seal directory must be outside the checkout');
  const info = lstatSync(outputArg);
  assert(info.isDirectory() && info.uid === process.getuid() && (info.mode & 0o077) === 0,
    'seal directory must be private and owned by the custodian');

  const sealFile = 'holdout.private.json';
  const scheduleFile = 'schedule.private.json';
  if (action === 'seal') assert(!existsSync(join(output, sealFile)), 'holdout already sealed');
  const { catalogSha256, finalInputsSha256, schedule, slotCount, caseIds, eligible } = loadInputs(output);
  if (action === 'freeze') createOnce(join(output, scheduleFile), schedule);
  assert(existsSync(join(output, scheduleFile)), 'missing frozen schedule');
  assert(readPrivate(output, scheduleFile).equals(Buffer.from(schedule)), 'schedule differs from the frozen schedule');
  const scheduleSha256 = sha(schedule);
  if (action === 'freeze') return { scheduleSha256, slotCount };

  const schema = 'thras.m8.holdout/v2';
  let manifest;
  if (action === 'seal') {
    let holdout;
    for (let attempt = 0; attempt < 128; attempt++) {
      const remaining = [...eligible];
      const draw = Array.from({ length: 6 }, () => remaining.splice(randomInt(remaining.length), 1)[0]);
      if (diversity(draw)) {
        holdout = draw;
        break;
      }
    }
    assert(holdout, 'could not draw a diverse holdout');
    manifest = json({ schema, sealedAt: new Date().toISOString(), catalogSha256, finalInputsSha256, scheduleSha256,
      nonce: randomBytes(32).toString('hex'), holdout, development: caseIds.filter((id) => !holdout.includes(id)) });
    assert(createOnce(join(output, sealFile), manifest), 'holdout already sealed');
  } else {
    manifest = readPrivate(output, sealFile).toString('utf8');
  }
  const seal = JSON.parse(manifest);
  assert(seal.schema === schema && seal.catalogSha256 === catalogSha256 && seal.finalInputsSha256 === finalInputsSha256 &&
    seal.scheduleSha256 === scheduleSha256, 'holdout does not bind the frozen inputs and schedule');
  assert(digest(seal.nonce) && new Date(seal.sealedAt).toISOString() === seal.sealedAt &&
    Array.isArray(seal.holdout) && seal.holdout.length === 6 && new Set(seal.holdout).size === 6 &&
    seal.holdout.every((id) => eligible.includes(id)) && diversity(seal.holdout) &&
    JSON.stringify(seal.development) === JSON.stringify(caseIds.filter((id) => !seal.holdout.includes(id))),
  'invalid sealed holdout');
  return { schema: 'thras.m8.holdout-receipt/v2', sealedAt: seal.sealedAt, sha256: sha(manifest), catalogSha256,
    holdoutCount: 6, developmentCount: 18 };
}

try {
  console.log(JSON.stringify(main()));
} catch (error) {
  // Filesystem and JSON parser errors can contain private paths or excerpts.
  console.error(error instanceof assert.AssertionError ? error.message : 'could not read or write the private signoff package');
  process.exitCode = 1;
}
