import { mkdtempSync, readFileSync, realpathSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { baseline, checkout, filePaths, rejectOverlap, run, startingRevision, toolchain } from './fixture.mjs';

// The oracle does not consume the provider, LSP ranges, CLI journal, proposed
// patch, or any candidate test/script. It expects a symbol-only rename.
const expected = new Map([
  ['packages/core/src/index.ts',
    'export function formatMoney(cents: number): string {\n  return `$${(cents / 100).toFixed(2)}`;\n}\n'],
  ['packages/facade/src/index.ts',
    "export { formatMoney } from '@ts-01/core';\n"],
  ['packages/app/src/index.ts',
    "import { formatMoney } from '@ts-01/facade';\n" +
    "import { formatMoney as renderTotal } from '@ts-01/facade';\n\n" +
    'export const cartTotal = formatMoney(1299);\n' +
    'export const invoiceTotal = renderTotal(499);\n' +
    "export const auditLabel = 'formatTotal';\n"],
]);

function verify(path, prefix) {
  const workspace = realpathSync(path);
  rejectOverlap(workspace, checkout);
  const home = mkdtempSync(join(realpathSync(tmpdir()), 'thras-ts-01-verify-'));
  try {
    rejectOverlap(workspace, home);
    const tools = toolchain(prefix, workspace, home);
    const git = (...args) => run(workspace, home, 'git', ...args);
    if (git('rev-parse', 'HEAD') !== startingRevision || git('diff', '--cached', '--name-only') !== '') {
      throw new Error('fixture HEAD or index changed');
    }
    const original = filePaths(baseline);
    if (JSON.stringify(original) !== JSON.stringify(filePaths(workspace, true))) {
      throw new Error('candidate file inventory differs from the fixture');
    }
    const changed = [];
    for (const file of original) {
      const before = readFileSync(join(baseline, file));
      const want = expected.has(file) ? Buffer.from(expected.get(file)) : before;
      if (!readFileSync(join(workspace, file)).equals(want)) throw new Error(`incorrect candidate contents: ${file}`);
      if (!before.equals(want)) changed.push(file);
    }
    const diff = git('diff', '--name-only').split('\n');
    if (JSON.stringify(diff) !== JSON.stringify(changed) || git('diff', '--summary')) {
      throw new Error('unexpected tracked paths or mode changes');
    }
    run(workspace, home, process.execPath, tools.tsc, '--project', 'tsconfig.json');
    console.log(`TS-01 verifier: PASS (TypeScript ${tools.versions.typescript}; changed: ${changed.join(', ')}; original audit string and local alias preserved)`);
  } finally {
    rmSync(home, { recursive: true, force: true });
  }
}

try {
  if (process.argv.length !== 4) throw new Error('usage: node verify.mjs WORKSPACE /absolute/external/toolchain-prefix');
  verify(process.argv[2], process.argv[3]);
} catch (error) {
  console.error(`TS-01 verifier: FAIL (${error.message})`);
  process.exitCode = 1;
}
