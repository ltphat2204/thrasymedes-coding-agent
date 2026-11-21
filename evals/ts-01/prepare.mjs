import { chmodSync, copyFileSync, mkdirSync, mkdtempSync, realpathSync, rmSync, symlinkSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { baseline, checkout, filePaths, fixtureVersion, rejectOverlap, run, startingRevision, toolchain } from './fixture.mjs';

function prepare(prefix) {
  const root = mkdtempSync(join(realpathSync(tmpdir()), 'thras-ts-01-'));
  const workspace = join(root, 'workspace');
  const home = join(root, 'home');
  try {
    rejectOverlap(workspace, checkout);
    mkdirSync(workspace);
    mkdirSync(home);
    const tools = toolchain(prefix, root, home);
    const git = (...args) => run(workspace, home, 'git', ...args);
    git('init', '--quiet', '--template=', '--initial-branch=main', '--object-format=sha1');
    const paths = filePaths(baseline);
    for (const path of paths) {
      const dest = join(workspace, path);
      mkdirSync(dirname(dest), { recursive: true });
      copyFileSync(join(baseline, path), dest);
      chmodSync(dest, 0o644);
    }
    git('add', '--', ...paths);
    const revision = git('commit-tree', git('write-tree'), '-m', `TS-01 baseline v${fixtureVersion}`);
    if (revision !== startingRevision) throw new Error(`expected pinned revision ${startingRevision}, got ${revision}`);
    git('update-ref', 'HEAD', revision);
    run(workspace, home, 'pnpm', 'install', '--frozen-lockfile', '--offline', '--ignore-scripts', '--store-dir', join(root, 'store'));
    mkdirSync(join(workspace, 'node_modules'), { recursive: true });
    symlinkSync(tools.compiler, join(workspace, 'node_modules/typescript'), 'dir');
    run(workspace, home, process.execPath, tools.tsc, '--project', 'tsconfig.json');
    if (git('status', '--porcelain') !== '') throw new Error('fixture setup modified the pinned working tree');
    return { workspace, fixtureVersion, startingRevision, bin: tools.bin, versions: tools.versions };
  } catch (error) {
    rmSync(root, { recursive: true, force: true });
    throw error;
  }
}

try {
  if (process.argv.length !== 3) throw new Error('usage: node prepare.mjs /absolute/external/toolchain-prefix');
  console.log(JSON.stringify(prepare(process.argv[2])));
} catch (error) {
  console.error(`TS-01 preparation failed: ${error.message}`);
  process.exitCode = 1;
}
