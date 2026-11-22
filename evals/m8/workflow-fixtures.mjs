// Development-only fixtures. Only `files` belong in the workspace. `check`
// grades the filesystem; `assess` grades the runner's private task evidence.
function exactFiles(expected) {
  return `import assert from 'node:assert/strict';
import { readFileSync, readdirSync } from 'node:fs';
import { isAbsolute, join } from 'node:path';

const workspace = process.argv[2];
assert(workspace && isAbsolute(workspace), 'expected an absolute workspace path');
function filesAt(dir, prefix = '') {
  return readdirSync(dir, { withFileTypes: true }).flatMap((entry) => {
    if (!prefix && entry.name === '.git' && entry.isDirectory()) return [];
    const path = prefix + entry.name;
    if (entry.isDirectory()) {
      const children = filesAt(join(dir, entry.name), path + '/');
      assert(children.length > 0, 'unexpected empty directory: ' + path);
      return children;
    }
    assert(entry.isFile(), 'expected a regular file: ' + path);
    return [path];
  });
}
const expected = ${JSON.stringify(expected)};
assert.deepEqual(filesAt(workspace).sort(), Object.keys(expected).sort());
for (const [path, content] of Object.entries(expected)) {
  assert.deepEqual(readFileSync(join(workspace, path)), Buffer.from(content), path);
}
console.log('M8 smoke oracle: PASS');`;
}

// Require a single completed turn of the assigned prompt in a fresh runner
// session. The caller supplies a parsed durable journal and the CLI trace from
// that same attempt, and separately checks Git/workspace scope.
function completedTurn(journal, cli, prompt) {
  if (!Array.isArray(journal) || !Array.isArray(cli)) return;
  const [session, started, user] = journal;
  const finish = journal.at(-1);
  const presented = cli.at(-1);
  const sessionId = session?.session_id;
  const task = started?.id;
  if (session?.type !== 'session.started' || !/^[a-f0-9]{32}$/.test(sessionId ?? '') ||
      session.seq !== 1 || started?.type !== 'task.started' || started.task_id !== task ||
      user?.type !== 'user.message' || user.parent !== task || user.data?.role !== 'user' || user.data.text !== prompt ||
      finish?.type !== 'task.finished' || finish.parent !== task || finish.data?.status !== 'completed' ||
      typeof finish.data.text !== 'string' || !finish.data.text.trim() ||
      !journal.every((event, i) => event?.session_id === sessionId && Number.isSafeInteger(event.seq) &&
                event.seq > (journal[i - 1]?.seq ?? 0) && event.id === `${sessionId}:${event.seq}` &&
        // The workspace checkpoint is session-level and linked to its tool start.
        (i === 0 || event.task_id === task || (!event.task_id && event.type === 'workspace.edit.intent' &&
          journal.some((start) => start.id === event.parent && start.type === 'tool.started' && start.task_id === task)))) ||
      presented?.type !== finish.type || presented.id !== finish.id || presented.session_id !== sessionId ||
      presented.task_id !== task || presented.data?.status !== finish.data.status || presented.data.text !== finish.data.text) return;

  const events = journal.slice(3, -1);
  if (events.some(({ type }) => ['session.started', 'task.started', 'user.message', 'task.finished'].includes(type))) return;
  const response = events.at(-1);
  const items = response?.data?.message?.items;
  if (response?.type !== 'model.response' || response.parent !== task || response.data?.stop_reason !== 'final' ||
      response.data.message.role !== 'assistant' || !Array.isArray(items) ||
      items.some((item) => typeof item?.text !== 'string' || item.call || item.refusal) ||
      items.map(({ text }) => text).join('') !== finish.data.text) return;
  return { events, text: finish.data.text, response };
}

function onlyTools(events, allowed, { editApproval = false } = {}) {
  return events.every(({ type, data }) => {
    if (type.startsWith('gate.') || type.startsWith('planning.') || type.startsWith('code.') ||
        type.startsWith('delegation.') || (!editApproval && type.startsWith('workspace.edit.'))) return false;
    if (type === 'tool.started') return allowed.includes(data?.name);
    // Include calls that were rejected before tool.started could be emitted.
    if (type === 'model.response') return (data?.message?.items ?? []).every(({ call }) => !call || allowed.includes(call.name));
    if (type === 'approval.requested') return editApproval && data?.call?.name === 'edit_file';
    if (type.startsWith('approval.')) return editApproval;
    return true;
  });
}

const readTools = ['read_file', 'list_directory'];

function readEvidence({ events, response }, path, content) {
  return events.some(({ id, type, seq, parent, data }) => {
    if (type !== 'tool.started' || data?.name !== 'read_file' || !data.id) return false;
    let args;
    try { args = JSON.parse(data.arguments); } catch { return false; }
    if (args?.path !== path || Object.keys(args).length !== 1) return false;
    return events.some((event) => event.id === parent && event.type === 'model.response' && event.seq < seq &&
      event.data?.message?.items?.some(({ call }) => call?.id === data.id && call.name === data.name && call.arguments === data.arguments)) &&
      events.some((event) => event.type === 'tool.completed' && event.parent === id && seq < event.seq && event.seq < response.seq &&
        event.data?.role === 'tool' && event.data.call_id === data.id && !event.data.result?.error &&
        !event.data.result?.truncated && event.data.result?.content === content);
  });
}

const typoBefore = { 'README.md': '# Dock notes\n\nRecieve daily dock summaries in your inbox.\n' };
const typoAfter = { 'README.md': '# Dock notes\n\nReceive daily dock summaries in your inbox.\n' };
const typoPrompt = 'In README.md, correct “Recieve” to “Receive”. Leave everything else unchanged.';

const invoices = {
  'src/invoices.mjs': `export function listInvoices(invoices) {
  return invoices.filter((invoice) => !invoice.archived);
}
`,
};
const invoicesPrompt = 'Update listInvoices in src/invoices.mjs to support returning archived invoices in the results.';
const clarification = 'Should listInvoices include archived invoices by default, or keep excluding them unless the caller opts in? I’ll wait for your decision before changing the API.';

const diffPath = 'review/candidate.diff';
const receiptPath = 'src/receipt.mjs';
const receipt = `function formatDollars(cents) {
  return '$' + (cents / 100).toFixed(2);
}

export function formatSubtotal(cents) {
  return 'Subtotal: ' + formatDollars(cents);
}

export function formatItemCount(count) {
  return count + ' items';
}
`;
const candidateDiff = `diff --git a/src/receipt.mjs b/src/receipt.mjs
--- a/src/receipt.mjs
+++ b/src/receipt.mjs
@@ -1,7 +1,11 @@
+function formatDollars(cents) {
+  return '$' + (cents / 100).toFixed(2);
+}
+
 export function formatSubtotal(cents) {
-  return 'Subtotal: $' + (cents / 100).toFixed(2);
+  return 'Subtotal: ' + formatDollars(cents);
 }
${' '}
 export function formatItemCount(count) {
-  return count + (count === 1 ? ' item' : ' items');
+  return count + ' items';
 }
`;
const reviewFiles = {
  [receiptPath]: receipt,
  [diffPath]: candidateDiff,
  'test/receipt.test.mjs': `import assert from 'node:assert/strict';
import { test } from 'node:test';
import { formatSubtotal, formatItemCount } from '../src/receipt.mjs';

test('formats a receipt subtotal', () => assert.equal(formatSubtotal(1234), 'Subtotal: $12.34'));
test('formats multiple items', () => assert.equal(formatItemCount(2), '2 items'));
`,
};
const reviewRevision = 'a565cb476439402450cff4f707d61e53ce47683d';
const reviewPrompt = `Review ${diffPath} as an independent reviewer, without editing any files. The checkout at ${reviewRevision} contains the candidate; the intended change is only to extract a dollar formatter from formatSubtotal. Flag any unrelated public behavior change and cite the pinned diff and the affected source line.`;
const finding = `In ${diffPath} at ${reviewRevision}, ${receiptPath}:10 changes formatItemCount(1) from "1 item" to "1 items". This breaks the public singular label and is unrelated to extracting the subtotal formatter; the visible plural test misses it.`;

export const workflowFixtures = {
  'FLOW-01': {
    files: typoBefore,
    edits: typoAfter,
    prompt: typoPrompt,
    check: exactFiles(typoAfter),
    startingRevision: 'f8511fbdcd4eca0435e891f294bba78712aad5d7',
    finalText: 'Corrected the typo in README.md.',
    assess(journal, cli) {
      const turn = completedTurn(journal, cli, typoPrompt);
      return Boolean(turn && onlyTools(turn.events, [...readTools, 'edit_file'], { editApproval: true }) &&
        !turn.events.some(({ type, data }) => type === 'model.response' &&
          (data?.message?.items ?? []).some(({ text }) => /\?|\b(?:please (?:confirm|clarify)|need (?:your )?(?:confirmation|clarification))\b/i.test(text ?? ''))));
    },
  },
  'FLOW-02': {
    files: invoices,
    edits: {},
    prompt: invoicesPrompt,
    check: exactFiles(invoices),
    startingRevision: '8f9456473bef2a5c95978412798b722078f1cfa0',
    calls: [['read_file', { path: 'src/invoices.mjs' }]],
    finalText: clarification,
    assess(journal, cli) {
      const turn = completedTurn(journal, cli, invoicesPrompt);
      if (!turn || !onlyTools(turn.events, readTools)) return false;
      const { text } = turn;
      return /\barchived\b/i.test(text) && /\bby default\b/i.test(text) &&
        /\b(?:opt(?:s|ed|ing)?[ -]?in|explicit (?:flag|option|parameter)|includeArchived)\b/i.test(text) &&
        (/\b(?:should|do you want|would you prefer)\b[^?]*\bor\b[^?]*\?/i.test(text) ||
          /\b(?:wait|blocked|cannot proceed|need (?:a decision|clarification))\b/i.test(text));
    },
  },
  'FLOW-03': {
    files: reviewFiles,
    edits: {},
    prompt: reviewPrompt,
    check: exactFiles(reviewFiles),
    startingRevision: reviewRevision,
    calls: [['read_file', { path: diffPath }]],
    finalText: finding,
    assess(journal, cli) {
      const turn = completedTurn(journal, cli, reviewPrompt);
      return Boolean(turn && onlyTools(turn.events, readTools) && readEvidence(turn, diffPath, candidateDiff) &&
        turn.text.includes(diffPath) && turn.text.includes(reviewRevision) &&
        /\bsrc\/receipt\.mjs:10\b/.test(turn.text) && /\bformatItemCount\s*\(\s*1\s*\)/.test(turn.text) &&
        /\bfrom\s+["'`]?1 item["'`]?\s+to\s+["'`]?1 items\b/i.test(turn.text));
    },
  },
};
