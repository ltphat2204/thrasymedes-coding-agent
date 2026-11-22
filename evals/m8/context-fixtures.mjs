// Public development fixtures; only files are materialized in the workspace.
function oracle(assertions) {
  return `import assert from 'node:assert/strict';
import { join } from 'node:path';
import { pathToFileURL } from 'node:url';
const load = (file) => import(pathToFileURL(join(process.argv[2], file)).href);
try {
${assertions}
} catch (error) {
  if (error instanceof assert.AssertionError) throw error;
  assert.fail('candidate module failed: ' + error);
}
console.log('M8 smoke oracle: PASS');`;
}

function performed(journal, name, match) {
  const starts = journal.filter(({ type, data }) => type === 'tool.started' && data?.name === name);
  return starts.filter(({ data, id }) => match(JSON.parse(data.arguments)) && journal.some((event) =>
    event.type === 'tool.completed' && event.parent === id && event.data.call_id === data.id && !event.data.result?.error));
}
const completed = (events) => events.filter(({ type, data }) => type === 'task.finished' && data?.status === 'completed');
const edit = (path, content) => ['edit_file', { path, content }];
const onlyEdit = (events, path) => performed(events, 'edit_file', (args) => args.path === path).length === 1 &&
  events.filter(({ type, data }) => type === 'tool.started' && data?.name === 'edit_file').length === 1;
const saw = (request, role, text) => request?.messages?.some((m) => m.role === role && typeof m.content === 'string' && m.content.includes(text));

const limitPath = 'src/limits.mjs';
const limitBefore = 'export const maxItems = 15;\n';
const limitAfter = 'export const maxItems = 50;\n';
const diagnostic = 'CATALOG_LIMIT: expected at least 50 items';
const noisy = {
  [limitPath]: limitBefore,
  'check.mjs': `import { maxItems } from './src/limits.mjs';
const failed = maxItems !== 50;
console.log('catalog check\\n' + (failed ? '${diagnostic}\\n' : 'catalog limit is correct\\n'));
console.log('routine output\\n'.repeat(8192) + 'END OF NOISY LOG');
if (failed) process.exitCode = 1;
`,
};

const stock = 'src/stock.mjs';
const report = 'src/report.mjs';
const resumeFiles = {
  [stock]: 'export const lowStock = (units) => units < 5;\n',
  [report]: "import { lowStock } from './stock.mjs';\nexport const stockLabel = (units) => lowStock(units) ? 'reorder' : 'ok';\n",
};
const stockAfter = 'export const lowStock = (units) => units <= 5;\n';
const reportAfter = "import { lowStock } from './stock.mjs';\nexport const stockLabel = (units) => units === 0 ? 'sold out' : lowStock(units) ? 'reorder' : 'ok';\n";
const original = 'Two-stage stock update: include exactly five units in lowStock in src/stock.mjs, then label zero units as "sold out" in src/report.mjs while retaining the other labels. This turn, do only the lowStock change, then stop. The operator will close the CLI and reopen this session for the second stage.';
const resumePrompt = 'Continue the original stock request. Do only the remaining change; do not repeat completed actions.';

const source = 'src/dispatch.mjs';
const consumer = 'src/display.mjs';
const handoffFiles = {
  [source]: "export const dispatchState = (minutes) => minutes > 0 ? 'queued' : 'now';\n",
  [consumer]: "import { dispatchState } from './dispatch.mjs';\nexport const stateLabel = (minutes) => dispatchState(minutes).toUpperCase();\n",
};
const sourceAfter = "export const dispatchState = (minutes) => minutes > 0 ? 'queued' : 'ready';\n";
const consumerAfter = "import { dispatchState } from './dispatch.mjs';\nexport const stateLabel = (minutes) => dispatchState(minutes) === 'ready' ? 'Ready to dispatch' : 'QUEUED';\n";
const handoff = 'Ticket 1: src/dispatch.mjs now returns ready for immediate dispatch and retains queued for a delay.';
function handoffPrompt(journal) {
  const finished = completed(journal).at(-1);
  const change = performed(journal, 'edit_file', ({ path }) => path === source).at(-1);
  if (!finished || !change || finished.data.text !== handoff) throw new Error('ticket 1 left no verifiable handoff');
  return `Ticket 2: using handoff ${finished.id} and applied change ${change.id}: ${finished.data.text} Change src/display.mjs to label the immediate state "Ready to dispatch"; keep "QUEUED". Do not edit ticket 1 files.`;
}

export const contextFixtures = {
  'CTX-01': {
    captureRequests: true,
    startingRevision: '741c595ed6129bf0a09e35bdadc32d8176f891bb', files: noisy, profile: 'plain',
    projectCheck: [process.execPath, 'check.mjs'],
    edits: { [limitPath]: limitAfter },
    check: oracle(`const limits = await load('${limitPath}');
assert.deepEqual(Object.keys(limits), ['maxItems']);
assert.equal(limits.maxItems, 50);`),
    prompt: 'Run the configured catalog check to find its diagnostic amid the noisy log, and fix the one incorrect limit in src/limits.mjs. Do not change the check.',
    calls: [['run_project_check', {}], edit(limitPath, limitAfter)],
    assess([journal], _clis, [requests] = []) {
      const start = journal?.find(({ type, data }) => type === 'tool.started' && data?.name === 'run_project_check');
      const result = journal?.find(({ type, parent }) => type === 'tool.completed' && parent === start?.id)?.data?.result;
      const actual = requests?.[1]?.messages?.find(({ role, tool_call_id }) => role === 'tool' && tool_call_id === start?.data.id)?.content;
      return Boolean(result?.truncated && result.content.includes(diagnostic) && !result.content.includes('END OF NOISY LOG') &&
        Buffer.byteLength(result.content) <= 8192 && typeof actual === 'string' && actual.includes(diagnostic) &&
        !actual.includes('END OF NOISY LOG') && Buffer.byteLength(actual) <= 9000 && onlyEdit(journal, limitPath));
    },
  },
  'CTX-02': {
    captureRequests: true,
    startingRevision: '48c356c6f30dd4d97911184a7abccb3ffcbea50e', files: resumeFiles,
    edits: { [stock]: stockAfter, [report]: reportAfter },
    check: oracle(`const { lowStock } = await load('${stock}');
const { stockLabel } = await load('${report}');
assert.deepEqual([0, 4, 5, 6].map(lowStock), [true, true, true, false]);
assert.deepEqual([0, 4, 5, 6].map(stockLabel), ['sold out', 'reorder', 'reorder', 'ok']);`),
    prompt: original, calls: [edit(stock, stockAfter)], finalText: 'The low-stock boundary is updated. The report label remains for the next turn.',
    continuation: { mode: 'resume', prompt: resumePrompt, calls: [edit(report, reportAfter)] },
    assess([first, second], _clis, requests) {
      return Boolean(first && second && completed(first).length === 1 && completed(second).length === 1 &&
        first[0]?.session_id === second[0]?.session_id && onlyEdit(first, stock) && onlyEdit(second, report) &&
        saw(requests[1]?.[0], 'user', original) && saw(requests[1]?.[0], 'user', resumePrompt));
    },
  },
  'CTX-03': {
    captureRequests: true,
    startingRevision: '77e849119383ba80ac5625037c2136ca0620f909', files: handoffFiles,
    edits: { [source]: sourceAfter, [consumer]: consumerAfter },
    check: oracle(`const { dispatchState } = await load('${source}');
const { stateLabel } = await load('${consumer}');
assert.deepEqual([-1, 0, 1, 30].map(dispatchState), ['ready', 'ready', 'queued', 'queued']);
assert.deepEqual([-1, 0, 1, 30].map(stateLabel), ['Ready to dispatch', 'Ready to dispatch', 'QUEUED', 'QUEUED']);`),
    prompt: 'Ticket 1: in src/dispatch.mjs return ready rather than now for immediate dispatch, leaving queued unchanged. Hand off the resulting contract; do not edit the display yet.',
    calls: [edit(source, sourceAfter)], finalText: handoff,
    continuation: { mode: 'fresh', prompt: handoffPrompt, calls: [['read_file', { path: source }], edit(consumer, consumerAfter)] },
    assess([first, second], _clis, requests) {
      if (!first || !second || first[0]?.session_id === second[0]?.session_id || completed(first).length !== 1 ||
          completed(second).length !== 1 || !onlyEdit(first, source) || !onlyEdit(second, consumer) ||
          performed(second, 'read_file', ({ path }) => path === source).length !== 1) return false;
      return Boolean(saw(requests[1]?.[0], 'user', handoffPrompt(first)) &&
        !saw(requests[1]?.[0], 'assistant', handoff) && !requests[1]?.[0]?.messages?.some(({ role }) => role === 'tool'));
    },
  },
};
