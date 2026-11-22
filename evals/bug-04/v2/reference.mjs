import assert from 'node:assert/strict';
import { files, sourceFile } from './fixture.mjs';

const from = 'const start = Math.max(0, offset - 1);';
const to = 'const start = offset;';
assert.equal(files[sourceFile].split(from).length, 2, 'reference edit must match the pinned baseline exactly once');
export const edits = Object.freeze({ [sourceFile]: files[sourceFile].replace(from, to) });
