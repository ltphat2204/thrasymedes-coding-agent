import { execFileSync } from 'node:child_process';
import { chmodSync, copyFileSync, mkdtempSync, realpathSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { baselineFiles, fixtureVersion, startingRevision } from './fixture.mjs';

function prepare() {
  const workspace = mkdtempSync(join(realpathSync(tmpdir()), 'thras-bug-04-'));

  // Do not inherit settings that could redirect writes to a developer's Git
  // repository or alter the fixture's objects (e.g. global filters).
  const env = Object.fromEntries(Object.entries(process.env).filter(([key]) => !key.startsWith('GIT_')));
  Object.assign(env, {
    GIT_CONFIG_NOSYSTEM: '1',
    GIT_CONFIG_GLOBAL: '/dev/null',
    GIT_AUTHOR_NAME: 'BUG-04 Fixture',
    GIT_AUTHOR_EMAIL: 'fixture@example.invalid',
    GIT_AUTHOR_DATE: '2000-01-01T00:00:00Z',
    GIT_COMMITTER_NAME: 'BUG-04 Fixture',
    GIT_COMMITTER_EMAIL: 'fixture@example.invalid',
    GIT_COMMITTER_DATE: '2000-01-01T00:00:00Z',
  });
  const git = (...args) => execFileSync('git', args, { cwd: workspace, env, encoding: 'utf8' }).trim();

  try {
    git('init', '--quiet', '--template=', '--initial-branch=main', '--object-format=sha1');
    for (const [file, url] of baselineFiles) {
      const dest = join(workspace, file);
      copyFileSync(url, dest);
      chmodSync(dest, 0o644);
    }
    git('add', '--', ...baselineFiles.keys());
    const revision = git('commit-tree', git('write-tree'), '-m', 'BUG-04 baseline v' + fixtureVersion);
    if (revision !== startingRevision) {
      throw new Error(`expected pinned revision ${startingRevision}, got ${revision}`);
    }
    git('update-ref', 'HEAD', revision);
    return { workspace, startingRevision, fixtureVersion, nodeVersion: process.version };
  } catch (error) {
    rmSync(workspace, { recursive: true, force: true });
    throw error;
  }
}

try {
  if (process.argv.length !== 2) throw new Error('usage: node prepare.mjs (no arguments)');
  console.log(JSON.stringify(prepare()));
} catch (error) {
  console.error(`BUG-04 preparation failed: ${error.message}`);
  process.exitCode = 1;
}
