export const fixtureVersion = '1';
export const startingRevision = '7fe4d463191f3d68f929ec4194f36838888a152a';
export const sourceFile = 'pagination.cjs';

// The .txt suffix keeps the intentionally failing check out of the eval suite.
export const baselineFiles = new Map([
  [sourceFile, new URL('./baseline/pagination.cjs', import.meta.url)],
  ['pagination.test.cjs', new URL('./baseline/pagination.test.cjs.txt', import.meta.url)],
]);
