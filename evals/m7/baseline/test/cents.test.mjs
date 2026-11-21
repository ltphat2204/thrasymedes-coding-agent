import assert from 'node:assert/strict';
import { test } from 'node:test';
import { roundCents } from '../src/cents.ts';

test('rounds to the nearest whole cent', () => {
  assert.equal(roundCents(2.6), 3);
  assert.equal(roundCents(2.4), 2);
  assert.equal(roundCents(0), 0);
});
