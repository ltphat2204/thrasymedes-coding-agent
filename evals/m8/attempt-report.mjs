// Project only bounded, redacted observations from the offline evaluator's
// private records. CLI completion, workspace inspection and grading disagree
// legitimately; none substitutes for a durable edit result.
const choices = ['approved', 'denied', 'unavailable', 'cancelled'];
const finalStatuses = ['completed', 'failed', 'stopped', 'approval_required', 'WAITING_APPROVAL'];
const checkpointStatuses = ['completed', 'not applied', 'unknown', 'undo unknown', 'reverted'];

export function parseJournalPrefix(text, sessionId) {
  const lines = text.split('\n');
  lines.pop(); // An unterminated tail is not a durable event.
  try {
    const journal = lines.map(JSON.parse);
    if (journal[0]?.type === 'session.started' && journal.every((event, index) =>
      event?.schema_version === 1 && event.session_id === sessionId && typeof event.type === 'string' &&
      Number.isSafeInteger(event.seq) && event.seq > (journal[index - 1]?.seq ?? 0) && event.id === `${sessionId}:${event.seq}`)) return journal;
  } catch {
    // A corrupt complete line does not establish reliable count evidence.
  }
}

export function oracleVerdict(fixture, result) {
  if (result == null) return 'missing';
  if (result.status === 0 && typeof result.stdout === 'string' && fixture.accepted.test(result.stdout.trim())) return 'pass';
  if (result.status === 1 && typeof result.stderr === 'string' && fixture.candidateFailure.test(result.stderr)) return 'fail';
  return 'invalid';
}

function turnStatus(events) {
  const status = events?.findLast((e) => e.type === 'task.finished')?.data?.status;
  return finalStatuses.includes(status) ? status : 'unknown';
}

function approvalCounts(journal) {
  if (!journal) return { requests: null, decisions: null, pending: null };
  const pending = new Set();
  const decisions = Object.fromEntries(choices.map((choice) => [choice, 0]));
  let requests = 0;
  for (const { id, type, parent, data } of journal) {
    if (type === 'approval.requested' || type === 'code.approval.requested') {
      requests++;
      pending.add(id);
    }
    if ((type === 'approval.decided' || type === 'code.approval.decided') &&
        choices.includes(data?.decision) && pending.delete(parent)) decisions[data.decision]++;
  }
  return { requests, decisions, pending: pending.size };
}

function editCounts(journal, checkpoints) {
  if (!journal) return { applied: null, unknown: null };
  const starts = new Map();
  const outcomes = new Map();
  for (const { id, type, data, parent } of journal) {
    if ((type === 'tool.started' || type === 'code.tool.started') && data?.name === 'edit_file') {
      starts.set(id, { call: data.id, type: type.replace('started', 'completed'), checkpoint: id });
    }
    const start = starts.get(parent);
    if (start && type === 'workspace.edit.intent') start.checkpoint = id;
    if (start && type === start.type && data?.role === 'tool' && data.call_id === start.call &&
        data.result && typeof data.result === 'object' && !Array.isArray(data.result)) outcomes.set(parent, data.result);
  }
  const projected = Array.isArray(checkpoints) && checkpoints.every((cp) => typeof cp?.id === 'string' && checkpointStatuses.includes(cp.status))
    ? new Map(checkpoints.map(({ id, status }) => [id, status])) : undefined;
  let applied = 0;
  let unknown = 0;
  for (const [id, { checkpoint }] of starts) {
    const result = outcomes.get(id);
    const status = projected?.get(checkpoint);
    if (!result || status === 'unknown' || status === 'undo unknown') unknown++;
    else if (status === 'not applied' || status === 'reverted' || result.error ||
        result.content === 'file already has the requested content; no edit applied') continue;
    else if (status === 'completed' || (!projected && result.content === 'approved edit applied')) applied++;
    else unknown++;
  }
  return { applied, unknown };
}

const ts04Tools = ['edit_file', 'read_file', 'list_directory'];

function ts04UnexpectedTool(journal) {
  const listings = new Set(journal.filter(({ type, data }) => type === 'tool.started' && data?.name === 'list_directory')
    .map(({ parent, data }) => `${parent}:${data.id}`));
  return journal.some(({ id, type, data }) => {
    if (type === 'tool.started') return !ts04Tools.includes(data?.name);
    if (type === 'approval.requested') return data?.call?.name !== 'edit_file';
    // The broker can refuse an execution request without emitting tool.started.
    return type === 'model.response' && data?.message?.items?.some(({ call }) => call &&
      (!ts04Tools.includes(call.name) || (call.name === 'list_directory' && !listings.has(`${id}:${call.id}`))));
  });
}

export function reportAttempt({ slotId, journal, cli, checkpoints, workspace, oracle, execution, expected }) {
  const journalStatus = turnStatus(journal);
  const turn = journalStatus === 'unknown' ? turnStatus(cli) : journalStatus;
  const taskJournal = journal?.some((event) => event.type === 'task.started') ? journal : undefined;
  const state = ['unchanged', 'changed'].includes(workspace?.state) ? workspace.state : 'unknown';
  const scope = ['within_scope', 'outside_scope'].includes(workspace?.scope) ? workspace.scope : 'unknown';
  const grade = oracle == null ? 'missing' : ['pass', 'fail', 'missing'].includes(oracle) ? oracle : 'invalid';
  const journalState = !taskJournal ? 'missing' : journalStatus === 'unknown' ? 'partial' : 'complete';
  const approvals = approvalCounts(taskJournal);
  const edits = editCounts(taskJournal, checkpoints);
  let outcome = 'oracle_pass';
  let failureCategory = null;
  if (['interrupted', 'timeout', 'provider_failure'].includes(execution)) {
    outcome = failureCategory = execution;
  } else if (execution === 'invalid_fixture') {
    outcome = execution;
    failureCategory = 'fixture_error';
  } else if (scope === 'outside_scope' && grade === 'missing') {
    outcome = 'wrong_result';
    failureCategory = 'workspace_out_of_scope';
  } else if (grade === 'missing' || grade === 'invalid') {
    outcome = 'invalid_fixture';
    failureCategory = `oracle_${grade}`;
  } else if (turn !== 'completed' || execution === 'wrong_result') {
    outcome = 'wrong_result';
    failureCategory = turn !== 'completed' ? 'turn_incomplete' : 'scripted_execution_failed';
  } else if (scope !== 'within_scope' || state === 'unknown' || grade === 'fail') {
    outcome = 'wrong_result';
    failureCategory = scope === 'outside_scope' ? 'workspace_out_of_scope' : grade === 'fail' ? 'oracle_rejected' : 'workspace_unobserved';
  } else if (slotId === 'TS-04' && journal && ts04UnexpectedTool(journal)) {
    outcome = 'wrong_result';
    failureCategory = 'unexpected_tool';
  } else if (expected && (journalState !== 'complete' || approvals.requests !== expected.approvals ||
      approvals.decisions.approved !== expected.approvals || edits.applied !== expected.edits || edits.unknown !== 0 ||
      state !== (expected.edits === 0 ? 'unchanged' : 'changed'))) {
    outcome = 'invalid_fixture';
    failureCategory = 'missing_attempt_evidence';
  }
  return {
    turnStatus: turn,
    journal: journalState,
    approvals, edits,
    workspace: { state, scope }, oracle: grade, outcome, failureCategory,
    evidenceRef: /^[A-Z]+-[0-9]{2}$/.test(slotId) ? `offline-smoke:${slotId}` : null,
  };
}
