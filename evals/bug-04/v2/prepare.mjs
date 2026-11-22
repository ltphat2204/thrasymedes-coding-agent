import { execFileSync } from 'node:child_process';
import { chmodSync, mkdirSync, mkdtempSync, realpathSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { files, fixtureVersion, startingRevision } from './fixture.mjs';

function prepare() {
  const workspace = mkdtempSync(join(realpathSync(tmpdir()), 'thras-bug-04-v2-'));
  // Match the offline runner's fixed Git settings without inheriting a user's Git config.
  const env = Object.fromEntries(Object.entries(process.env).filter(([key]) => !key.startsWith('GIT_')));
  Object.assign(env, {
    GIT_CONFIG_NOSYSTEM: '1',
    GIT_CONFIG_GLOBAL: '/dev/null',
    GIT_AUTHOR_NAME: 'M8 Fixture',
    GIT_AUTHOR_EMAIL: 'fixture@example.invalid',
    GIT_AUTHOR_DATE: '2000-01-01T00:00:00Z',
    GIT_COMMITTER_NAME: 'M8 Fixture',
    GIT_COMMITTER_EMAIL: 'fixture@example.invalid',
    GIT_COMMITTER_DATE: '2000-01-01T00:00:00Z',
  });
  const git = (...args) => execFileSync('git', args, { cwd: workspace, env, encoding: 'utf8' }).trim();

  try {
    git('init', '--quiet', '--template=', '--initial-branch=main', '--object-format=sha1');
    for (const [file, text] of Object.entries(files)) {
      const dest = join(workspace, file);
      mkdirSync(dirname(dest), { recursive: true });
      writeFileSync(dest, text);
      chmodSync(dest, 0o644);
    }
    git('add', '--', ...Object.keys(files));
    // Preserve the runner's commit recipe; this label is not the fixture version.
    const revision = git('commit-tree', git('write-tree'), '-m', 'BUG-04 smoke baseline v1');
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
