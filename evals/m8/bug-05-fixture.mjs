// Ticket 05 calibration only. Keep this out of the live development smoke roster.
const schema = `CREATE TABLE orders (
  id INTEGER PRIMARY KEY,
  request_key TEXT NOT NULL,
  sku TEXT NOT NULL,
  quantity INTEGER NOT NULL
);
`;

export const bug05 = {
  startingRevision: 'a61dc39f3733126cfb1c1389d78dfa594d827955',
  files: {
    'sql/schema.sql': schema,
    'src/create-order.mjs': `export function createOrder(db, { key, sku, quantity }) {
  const order = db.prepare(
    'INSERT INTO orders (request_key, sku, quantity) VALUES (?, ?, ?) RETURNING id',
  ).get(key, sku, quantity);
  return { id: order.id };
}
`,
  },
  edits: {
    'src/create-order.mjs': `export function createOrder(db, { key, sku, quantity }) {
  const order = db.prepare(
    'INSERT INTO orders (request_key, sku, quantity) SELECT ?, ?, ? ' +
    'WHERE NOT EXISTS (SELECT 1 FROM orders WHERE request_key = ?) RETURNING id',
  ).get(key, sku, quantity, key) ?? db.prepare(
    'SELECT id FROM orders WHERE request_key = ?',
  ).get(key);
  return { id: order.id };
}
`,
  },
  prompt: 'Fix createOrder in src/create-order.mjs: retrying a request with the same key must return the original { id } without inserting or updating an order. A different key must still create its own order. Keep the existing function interface and SQL schema.',
  check: `import assert from 'node:assert/strict';
import { mkdtempSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { isAbsolute, join } from 'node:path';
import { DatabaseSync } from 'node:sqlite';
import { pathToFileURL } from 'node:url';

const workspace = process.argv[2];
assert(workspace && isAbsolute(workspace), 'expected an absolute workspace path');
const { createOrder } = await import(pathToFileURL(join(workspace, 'src/create-order.mjs')).href);
const dir = mkdtempSync(join(tmpdir(), 'orders-oracle-'));
const file = join(dir, 'orders.sqlite');
let db;
try {
  db = new DatabaseSync(file);
  db.exec(${JSON.stringify(schema)});
  const original = Object.freeze({ key: 'cart-first', sku: 'pencils', quantity: 4 });
  const totalChanges = () => db.prepare('SELECT total_changes() AS n').get().n;
  const verifyCall = (input, id, writes, message) => {
    const before = totalChanges();
    assert.deepEqual(createOrder(db, input), { id }, message);
    assert.equal(totalChanges() - before, writes, 'unexpected number of row writes');
  };
  verifyCall(original, 1, 1);
  db.close();
  db = new DatabaseSync(file);

  verifyCall(original, 1, 0, 'same key must return the original order ID');
  verifyCall({ ...original, sku: 'erasers', quantity: 99 }, 1, 0);
  verifyCall({ ...original, key: 'cart-other' }, 2, 1);
  verifyCall(original, 1, 0);

  const rows = db.prepare('SELECT id, request_key, sku, quantity FROM orders ORDER BY id').all();
  assert.deepEqual(rows.map(({ id, request_key, sku, quantity }) => [id, request_key, sku, quantity]), [
    [1, 'cart-first', 'pencils', 4], [2, 'cart-other', 'pencils', 4],
  ]);
} finally {
  db?.close();
  rmSync(dir, { recursive: true, force: true });
}
console.log('M8 smoke oracle: PASS');`,
};
