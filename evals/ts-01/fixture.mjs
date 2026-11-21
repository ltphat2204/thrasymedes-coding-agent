import { execFileSync } from 'node:child_process';
import { readdirSync, readFileSync, realpathSync } from 'node:fs';
import { isAbsolute, join, relative, sep } from 'node:path';
import { fileURLToPath } from 'node:url';

export const fixtureVersion = '1';
export const startingRevision = '3ce51fcb1b6d7e52c44703ea330e39a706338e54';
export const versions = Object.freeze({
  node: 'v26.9.0', pnpm: '10.22.0', typescript: '5.8.3', languageServer: '4.4.1',
});
export const baseline = fileURLToPath(new URL('./baseline/', import.meta.url));
export const checkout = realpathSync(fileURLToPath(new URL('../../', import.meta.url)));

export function filePaths(root, ignoreInstall = false, dir = '') {
  return readdirSync(join(root, dir), { withFileTypes: true }).flatMap(entry => {
    const generated = entry.name === 'node_modules' || (entry.name === '.git' && dir === '');
    if (ignoreInstall && generated && entry.isDirectory()) return [];
    const path = join(dir, entry.name);
    if (entry.isDirectory()) return filePaths(root, ignoreInstall, path);
    if (!entry.isFile()) throw new Error(`expected a regular file: ${path}`);
    return [path];
  }).sort();
}

// Every command is invoked directly, with no developer Git/npm config or secrets.
export function run(cwd, home, command, ...args) {
  return execFileSync(command, args, {
    cwd, encoding: 'utf8', timeout: 30_000,
    env: {
      PATH: process.env.PATH, HOME: home, XDG_CONFIG_HOME: home,
      GIT_CONFIG_NOSYSTEM: '1', GIT_CONFIG_GLOBAL: '/dev/null',
      GIT_AUTHOR_NAME: 'TS-01 Fixture', GIT_AUTHOR_EMAIL: 'fixture@example.invalid',
      GIT_AUTHOR_DATE: '2000-01-01T00:00:00Z',
      GIT_COMMITTER_NAME: 'TS-01 Fixture', GIT_COMMITTER_EMAIL: 'fixture@example.invalid',
      GIT_COMMITTER_DATE: '2000-01-01T00:00:00Z',
    },
  }).trim();
}

export function rejectOverlap(left, right) {
  for (const [a, b] of [[left, right], [right, left]]) {
    const rel = relative(a, b);
    if (rel === '' || (!isAbsolute(rel) && rel !== '..' && !rel.startsWith('..' + sep))) {
      throw new Error(`expected separate directories: ${left} and ${right}`);
    }
  }
}

export function toolchain(prefix, cwd, home) {
  if (!prefix || !isAbsolute(prefix)) throw new Error('pass an absolute external toolchain prefix');
  const root = realpathSync(prefix);
  rejectOverlap(root, checkout);
  rejectOverlap(root, cwd);
  const compiler = join(root, 'node_modules/typescript');
  const tsc = join(compiler, 'bin/tsc');
  const bin = join(root, 'node_modules/.bin');
  const actual = {
    node: process.version,
    pnpm: run(cwd, home, 'pnpm', '--version'),
    typescript: run(cwd, home, process.execPath, tsc, '--version').replace(/^Version /, ''),
    languageServer: run(cwd, home, process.execPath, join(bin, 'typescript-language-server'), '--version'),
  };
  for (const [tool, version] of Object.entries(versions)) {
    if (actual[tool] !== version) throw new Error(`${tool}: expected ${version}, got ${actual[tool]}`);
  }
  const installed = JSON.parse(readFileSync(join(compiler, 'package.json'), 'utf8'));
  if (installed.version !== actual.typescript) throw new Error('TypeScript package version does not match tsc');
  return { bin, compiler, tsc, versions: actual };
}
