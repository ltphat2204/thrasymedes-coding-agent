const json = (value) => JSON.stringify(value, null, 2) + '\n';
const contract = 'packages/contracts/src/index.ts';
const caller = 'packages/app/src/index.ts';
const appConfig = 'packages/app/tsconfig.json';
const barrel = 'packages/app/src/public.ts';
const adapter = 'packages/app/src/adapter.ts';
const outputs = (project) => ({ composite: true, rootDir: 'src', outDir: `../../out/packages/${project}/src`,
  tsBuildInfoFile: `../../out/${project}.tsbuildinfo` });
const contractsConfig = { compilerOptions: outputs('contracts'), include: ['src'] };
const app = (options = {}) => ({
  compilerOptions: { ...outputs('app'), ...options },
  references: [{ path: '../contracts' }], include: ['src'],
});
const settings = (project) => json({ extends: '../../tsconfig.base.json', ...project });
const project = (files) => ({
  'tsconfig.json': json({ files: [], references: [{ path: 'packages/contracts' }, { path: 'packages/app' }] }),
  'tsconfig.base.json': json({ compilerOptions: { target: 'ES2022', module: 'Node16', strict: true, noEmitOnError: true, types: [] } }),
  'packages/contracts/tsconfig.json': settings(contractsConfig),
  [appConfig]: settings(app()),
  ...files,
});

const aliasRepair = settings(app({ paths: { '@stock/contracts': ['../contracts/src/index.ts'] } }));

const reducer = `import type { Action, Status } from '../../contracts/src/index.js';

export function reduce(status: Status, action: Action): Status {
  switch (action.type) {
    case 'queued': return { label: action.reason, retries: status.retries };
    case 'failed': return { label: action.reason, retries: status.retries + 1 };
    case 'cleared': return { label: '', retries: 0 };
    default: {
      const exhaustive: never = action;
      throw new Error(\`Unexpected action: \${exhaustive}\`);
    }
  }
}
`;
const mapper = `export function project<T, R>(rows: readonly T[], select: (row: T) => R): any[] {
  return rows.map(select);
}
`;
const delivery = {
  [contract]: `export interface ShippingRate {
  quote(grams: number): number;
}
`,
  [barrel]: `export type { ShippingRate } from '../../contracts/src/index.js';\n`,
  [adapter]: `import type { ShippingRate } from './public.js';

export class FlatRate implements ShippingRate {
  quote(grams: number): number {
    return 200 + 25 * Math.ceil(grams / 1000);
  }
}
`,
  [caller]: `import type { ShippingRate } from './public.js';

export const auditField = 'ShippingRate';
export function checkout(rate: ShippingRate, weights: readonly number[]): number {
  return weights.reduce((total, grams) => total + rate.quote(grams), 0);
}
`,
};

const deliveryPrompt = 'Rename the exported ShippingRate interface to DeliveryQuote across the contracts package, app barrel, implementation and caller. Remove the old type name, preserve quote behavior, and leave the ShippingRate audit string untouched.';
const units = 'packages/app/src/units.ts';
const wiredDelivery = {
  ...delivery,
  [adapter]: `import { kilogramsRoundedUp } from './units.js';\n${delivery[adapter].replace('Math.ceil(grams / 1000)', 'kilogramsRoundedUp(grams)')}`,
  [caller]: `import { FlatRate } from './adapter.js';\n${delivery[caller]}\nexport function estimateShipping(weights: readonly number[]): number {\n  return checkout(new FlatRate(), weights);\n}\n`,
};

export const ts05Matched = {
  fixtureVersion: '2', oracleVersion: '2', startingRevision: 'aaefd5ccaa45142818116b4c19a89debca45c4b3',
  prompt: deliveryPrompt,
  files: project({ ...wiredDelivery, [units]: 'export const kilogramsRoundedUp = (grams: number): number => Math.ceil(grams / 1000);\n' }),
  edits: Object.fromEntries(Object.entries(wiredDelivery).map(([file, text]) =>
    [file, text.replace(/\bShippingRate\b(?!')/g, 'DeliveryQuote')])),
};

export const tsFixtures = {
  'TS-02': {
    startingRevision: 'f72bf32ecfc79c64c5ee76953b6cd4df257856a1',
    prompt: 'Fix the action narrowing in the app reducer. Queue labels come from jobId and keep the retry count; failures show reason and increment retries; clearing resets both. Keep the exhaustive check and shared Action and Status contracts.',
    files: project({
      [contract]: `export type Action =
  | { type: 'queued'; jobId: string }
  | { type: 'failed'; reason: string }
  | { type: 'cleared' };
export interface Status { label: string; retries: number }
`,
      [caller]: reducer,
    }),
    edits: { [caller]: reducer.replace("case 'queued': return { label: action.reason", "case 'queued': return { label: action.jobId") },
  },
  'TS-03': {
    startingRevision: '338dddfce797e1d133c9e5416011d89af635d4cb',
    prompt: 'Fix the shared project mapping utility so it preserves the generic selector result for readonly input. Preserve mapping order and the public function signature apart from correcting its return type. Do not change callers.',
    files: project({
      [contract]: mapper,
      [caller]: `import { project } from '../../contracts/src/index.js';

export const stockIds = project([{ sku: 'tea' }, { sku: 'rice' }], row => row.sku);
`,
    }),
    edits: { [contract]: mapper.replace(': any[]', ': R[]') },
  },
  'TS-04': {
    fixtureVersion: '2',
    startingRevision: '3a63c8b4d5e6495182c452dc56811973a4bad801',
    prompt: 'Repair @stock/contracts resolution in the app tsconfig. Keep the import, project references, and behavior intact. Use the existing workspace sources and pinned toolchain; do not install anything.',
    files: project({
      [appConfig]: settings(app({ paths: { '@stock/contracts': ['../contracts/src/types.ts'] } })),
      [contract]: `export interface Stock { available: number; reserved: number }\n`,
      [caller]: `import type { Stock } from '@stock/contracts';

export function sellable(stock: Stock): number {
  return Math.max(0, stock.available - stock.reserved);
}
`,
    }),
    edits: { [appConfig]: aliasRepair },
    calls: [['read_file', { path: appConfig }], ['edit_file', { path: appConfig, content: aliasRepair }]],
  },
  'TS-05': {
    startingRevision: '33f2b599a076bd954249529d9d2c20074ae48d12',
    prompt: deliveryPrompt,
    files: project(delivery),
    edits: Object.fromEntries(Object.entries(delivery).map(([file, text]) =>
      [file, text.replace(/\bShippingRate\b(?!')/g, 'DeliveryQuote')])),
  },
};
