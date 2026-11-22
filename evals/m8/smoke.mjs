import assert from 'node:assert/strict';
import { existsSync, linkSync, lstatSync, mkdirSync, readFileSync, unlinkSync, writeFileSync } from 'node:fs';
import { randomUUID } from 'node:crypto';
import { join } from 'node:path';

const outcomes = ['provider_failure', 'timeout', 'wrong_result', 'invalid_fixture', 'oracle_pass'];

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

export function openSmoke(directory, cases, provenance) {
  assert(Array.isArray(cases) && cases.length === 6, 'smoke requires six cases');
  assert(['BUG-04', 'TS-01'].every((id) => cases.some((entry) => entry.id === id)),
    'smoke requires BUG-04 and TS-01');
  return openOfflineBatch(directory, cases, provenance);
}

export function openOfflineBatch(directory, cases, provenance) {
  assert(Array.isArray(cases) && cases.length > 0 && new Set(cases.map(({ id }) => id)).size === cases.length,
    'offline batch requires unique cases');
  const slots = cases.map(({ id, profile, timeoutMs = 600_000 }) => {
    assert(typeof id === 'string' && /^[A-Z]+-[0-9]{2}$/.test(id), 'invalid case ID');
    assert(['git', 'plain'].includes(profile), 'invalid workspace profile');
    assert(Number.isSafeInteger(timeoutMs) && timeoutMs > 0, 'invalid case timeout');
    return { id, profile, timeoutMs };
  });

  mkdirSync(directory, { recursive: true, mode: 0o700 });
  const info = lstatSync(directory);
  assert(info.isDirectory() && info.uid === process.getuid() && (info.mode & 0o077) === 0,
    'smoke evidence directory must be private');
  const manifest = JSON.stringify(provenance === undefined ? slots : { slots, provenance });
  const frozen = join(directory, 'schedule.json');
  createOnce(frozen, manifest);
  assert.equal(readFileSync(frozen, 'utf8') === manifest, true, 'smoke schedule differs from the frozen schedule');
  const started = (id) => join(directory, id + '.started');
  const finished = (id) => join(directory, id + '.outcome');

  return {
    claimNext() {
      for (const slot of slots) {
        if (createOnce(started(slot.id), new Date().toISOString())) return { ...slot };
      }
      return null;
    },
    finish(id, outcome) {
      assert(slots.some((slot) => slot.id === id) && existsSync(started(id)), 'attempt has not started');
      assert(outcomes.includes(outcome), 'invalid attempt outcome');
      assert(createOnce(finished(id), outcome), 'attempt already finished');
    },
    startedIDs() {
      return slots.filter(({ id }) => existsSync(started(id))).map(({ id }) => id);
    },
    summary() {
      const summary = { started: 0, neverStarted: 0, interrupted: 0,
        ...Object.fromEntries(outcomes.map((outcome) => [outcome, 0])) };
      for (const { id } of slots) {
        if (!existsSync(started(id))) {
          summary.neverStarted++;
          continue;
        }
        summary.started++;
        if (!existsSync(finished(id))) {
          summary.interrupted++;
          continue;
        }
        const outcome = readFileSync(finished(id), 'utf8');
        assert(outcomes.includes(outcome), 'corrupt attempt outcome');
        summary[outcome]++;
      }
      return summary;
    },
  };
}
