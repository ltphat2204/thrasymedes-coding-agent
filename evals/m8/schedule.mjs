import assert from 'node:assert/strict';

function validateCases(ids, count, label) {
  assert(Array.isArray(ids) && ids.length === count && new Set(ids).size === count &&
    ids.every((id) => typeof id === 'string' && /^[a-z0-9-]+$/i.test(id)),
  `${label} must contain ${count} unique case IDs`);
}

export function signoffSchedule(cases, repeated, paired) {
  validateCases(cases, 24, 'Signoff suite');
  validateCases(repeated, 8, 'Stability selection');
  validateCases(paired, 8, 'Delegation selection');
  assert([...repeated, ...paired].every((id) => cases.includes(id)), 'selection contains an unknown case');

  const slot = (study, caseId, build, attempt, delegate) => ({
    id: [study, caseId, build, attempt, delegate ? 'on' : 'off'].join('/'),
    study, caseId, build, attempt, delegate,
  });
  return [
    ...cases.flatMap((id) => ['M7', 'M8'].map((build) => slot('regression', id, build, 1, false))),
    ...repeated.flatMap((id) => [2, 3].map((attempt) => slot('stability', id, 'M8', attempt, false))),
    ...paired.flatMap((id, index) => {
      const first = index % 2 !== 0;
      return [first, !first].map((delegate) => slot('delegation', id, 'M8', 1, delegate));
    }),
  ];
}
