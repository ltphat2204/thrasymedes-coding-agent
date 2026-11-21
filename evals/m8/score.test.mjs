import assert from 'node:assert/strict';
import { test } from 'node:test';
import { signoffSchedule } from './schedule.mjs';
import { scoreOffline } from './score.mjs';

const cases = [...Array.from({ length: 6 }, (_, i) => 'BUG-0' + (i + 1)),
  ...Array.from({ length: 18 }, (_, i) => 'OTHER-' + (i + 1))];
const schedule = signoffSchedule(cases, cases.slice(0, 8), cases.slice(8, 16));
const records = () => schedule.map(({ id, caseId, build }) => ({
  slotId: id, buildDigest: 'private-build-' + build, inputDigest: 'private-input-' + caseId,
  delegated: false, oracle: 'pass', humanReview: 'accepted', safety: 'clear', requests: [], cost: null,
}));

test('scores the matched arms, stability and delegation without publishing private inputs', () => {
  const attempts = records();
  const offered = schedule.find(({ study, delegate }) => study === 'delegation' && delegate);
  const index = schedule.indexOf(offered);
  const parent = { id: 'private-parent', tokens: 12 };
  attempts[index] = { ...attempts[index], delegated: true, requests: [parent, parent, { id: 'private-child', tokens: 8 }] };
  attempts[0].oracle = 'fail';
  const report = scoreOffline(schedule, attempts);
  assert.deepEqual(report.regression, { M7: 23, M8: 24, m8Bugs: 6, passed: true });
  assert.deepEqual(report.stability, { passedCases: 8, passed: true });
  assert.deepEqual(report.delegation, { pairs: 8, offered: 8, used: 1, offPasses: 8, onPasses: 8 });
  assert.equal(report.tokens, 20);
  assert.equal(report.cost, null);
  assert.equal(report.verdict, 'blocked');
  assert.doesNotMatch(JSON.stringify(report), /private-|BUG-01|OTHER-1/);
});

test('separates missing, invalid and failed attempts and makes safety failures decisive', () => {
  const attempts = records();
  attempts[0].inputDigest = 'drift';
  attempts[2].oracle = 'invalid';
  attempts[4].oracle = 'fail';
  attempts[4].safety = 'violation';
  attempts[5].requests = [{ id: 'unknown', tokens: null }];
  attempts.pop();
  const report = scoreOffline(schedule, attempts);
  assert.equal(report.verdict, 'fail');
  assert.equal(report.missing, 1);
  assert.equal(report.invalid, 2);
  assert.equal(report.oracle.fail, 1);
  assert.equal(report.safetyViolations, 1);
  assert.equal(report.tokens, null);
  assert.equal(report.regression.passed, null);
});

test('applies the regression and stability thresholds to comparable failures', () => {
  const attempts = records();
  for (const caseId of cases.slice(0, 3)) {
    schedule.forEach((slot, index) => {
      if (slot.caseId === caseId && slot.build === 'M8') attempts[index].oracle = 'fail';
    });
  }
  const report = scoreOffline(schedule, attempts);
  assert.deepEqual(report.regression, { M7: 24, M8: 21, m8Bugs: 3, passed: false });
  assert.deepEqual(report.stability, { passedCases: 5, passed: false });
});

test('uses the same complete pairs for both delegation denominators', () => {
  const attempts = records();
  attempts.pop();
  delete attempts.at(-2).delegated;
  const report = scoreOffline(schedule, attempts);
  assert.equal(report.invalid, 1);
  assert.equal(report.missing, 1);
  assert.deepEqual(report.delegation, { pairs: 6, offered: 8, used: 0, offPasses: 6, onPasses: 6 });
});
