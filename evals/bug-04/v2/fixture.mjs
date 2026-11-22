import { readFileSync } from 'node:fs';

export const fixtureVersion = '2';
export const oracleVersion = '2';
export const startingRevision = '0fe658452d6f7f6f7027fb390b6d6ddc7887840b';
export const sourceFile = 'src/window.cjs';

// The .txt suffix excludes the intentionally failing check from the eval suite.
export const baselineFiles = new Map([
  ['package.json', new URL('./baseline/package.json', import.meta.url)],
  ['src/index.cjs', new URL('./baseline/src/index.cjs', import.meta.url)],
  ['src/collection.cjs', new URL('./baseline/src/collection.cjs', import.meta.url)],
  ['src/navigation.cjs', new URL('./baseline/src/navigation.cjs', import.meta.url)],
  [sourceFile, new URL('./baseline/src/window.cjs', import.meta.url)],
  ['test/collection.test.cjs', new URL('./baseline/test/collection.test.cjs.txt', import.meta.url)],
]);

export const files = Object.freeze(Object.fromEntries(
  [...baselineFiles].map(([path, input]) => [path, readFileSync(input, 'utf8')]),
));
