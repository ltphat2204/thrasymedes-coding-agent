import assert from 'node:assert/strict';
import { posix } from 'node:path';
import { scriptedCallId } from './scripted-provider.mjs';

const read = (path) => ['read_file', { path }];
const edit = (path, content) => ['edit_file', { path, content }];
const relative = (from, to) => {
  assert(to?.startsWith('./') || to?.startsWith('../'), `expected a relative dependency from ${from}`);
  return posix.join(posix.dirname(from), to);
};

function reply(requests, round, tool = 0) {
  const message = requests.at(-1).messages.find(({ role, tool_call_id }) =>
    role === 'tool' && tool_call_id === scriptedCallId(round, tool));
  const result = JSON.parse(message?.content ?? 'null');
  assert(result?.content && !result.error && !result.truncated, `missing complete read result at ${round}:${tool}`);
  return result.content;
}

export function bug04Route() {
  let entry, collection, dependencies;
  return [
    read('package.json'), // Conventional Node package metadata.
    (requests) => {
      entry = relative('package.json', JSON.parse(reply(requests, 0)).main);
      return [read(entry)];
    },
    (requests) => {
      const paginationImport = /\{\s*paginate\s*\}\s*=\s*require\(['"]([^'"]+)['"]\)/.exec(reply(requests, 1));
      collection = relative(entry, paginationImport?.[1]);
      return [read(collection)];
    },
    (requests) => {
      dependencies = [...reply(requests, 2).matchAll(/require\(['"]([^'"]+)['"]\)/g)]
        .map(([, dep]) => relative(collection, dep));
      return dependencies.map(read);
    },
    (requests) => {
      const repairs = dependencies.flatMap((file, i) => {
        const before = reply(requests, 3, i);
        const after = before.replace('const start = Math.max(0, offset - 1);', 'const start = offset;');
        return after === before ? [] : [edit(file, after)];
      });
      assert.equal(repairs.length, 1, 'expected one observed boundary error');
      return repairs;
    },
  ];
}

const imports = (file, text) => [...text.matchAll(/\bfrom\s+['"](\.[^'"]+\.js)['"]/g)]
  .map(([, dep]) => relative(file, dep.replace(/\.js$/, '.ts')));

export function ts05Route() {
  let appEntry, appDeps, transitiveDeps, dependencies;
  return [
    read('tsconfig.json'), // Conventional TypeScript solution metadata.
    (requests) => {
      const app = JSON.parse(reply(requests, 0)).references.find(({ path }) => posix.basename(path) === 'app');
      assert(app, 'expected the app project reference');
      appEntry = posix.join(app.path, 'src/index.ts'); // Generic entry convention, not a filename from the grader.
      return [read(posix.join(app.path, 'tsconfig.json')), read(appEntry)];
    },
    (requests) => {
      assert.equal(JSON.parse(reply(requests, 1)).compilerOptions.rootDir, 'src');
      appDeps = imports(appEntry, reply(requests, 1, 1));
      return appDeps.map(read);
    },
    (requests) => {
      dependencies = appDeps.map((file, i) => [file, reply(requests, 2, i)]);
      transitiveDeps = [...new Set(dependencies.flatMap((dep) => imports(...dep)))].filter((file) => !appDeps.includes(file));
      return transitiveDeps.map(read);
    },
    (requests) => {
      const sources = [[appEntry, reply(requests, 1, 1)], ...dependencies,
        ...transitiveDeps.map((file, i) => [file, reply(requests, 3, i)])];
      assert(sources.some(([, text]) => /export interface ShippingRate\b/.test(text)), 'expected a contract declaration');
      return sources.flatMap(([file, before]) => {
        const after = before.replace(/\bShippingRate\b(?!')/g, 'DeliveryQuote');
        return after === before ? [] : [edit(file, after)];
      });
    },
  ];
}
