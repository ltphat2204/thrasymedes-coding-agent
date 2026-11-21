import assert from 'node:assert/strict';
import { test } from 'node:test';
import { signoffSchedule } from './schedule.mjs';

const cases = Array.from({ length: 24 }, (_, index) => 'case-' + (index + 1));

test('freezes 80 unique slots with matched builds, repeats, and alternating delegation arms', () => {
  const slots = signoffSchedule(cases, cases.slice(0, 8), cases.slice(8, 16));
  assert.equal(slots.length, 80);
  assert.equal(new Set(slots.map(({ id }) => id)).size, 80);
  const regression = slots.filter(({ study }) => study === 'regression');
  assert.deepEqual(regression.filter(({ build }) => build === 'M7').map(({ caseId }) => caseId), cases);
  assert.deepEqual(regression.filter(({ build }) => build === 'M8').map(({ caseId }) => caseId), cases);
  assert(regression.every(({ delegate, attempt }) => !delegate && attempt === 1));
  const stability = slots.filter(({ study }) => study === 'stability');
  assert.equal(stability.length, 16);
  for (const caseId of cases.slice(0, 8)) {
    assert.deepEqual(stability.filter((slot) => slot.caseId === caseId).map(({ attempt }) => attempt), [2, 3]);
  }
  const delegation = slots.filter(({ study }) => study === 'delegation');
  assert.equal(delegation.length, 16);
  for (let pair = 0; pair < 8; pair++) {
    const arms = delegation.slice(pair * 2, pair * 2 + 2);
    assert.deepEqual(arms.map(({ caseId }) => caseId), Array(2).fill(cases[pair + 8]));
    assert.deepEqual(arms.map(({ delegate }) => delegate), pair % 2 === 0 ? [false, true] : [true, false]);
    assert(arms.every(({ build }) => build === 'M8'));
  }
});

test('rejects missing, duplicate, or unknown cases before scheduling a batch', () => {
  assert.throws(() => signoffSchedule(cases.slice(1), cases.slice(0, 8), cases.slice(8, 16)), /24 unique/);
  assert.throws(() => signoffSchedule(cases, Array(8).fill(cases[0]), cases.slice(8, 16)), /8 unique/);
  assert.throws(() => signoffSchedule(cases, cases.slice(0, 8), [...cases.slice(8, 15), 'unknown']), /unknown/);
});
