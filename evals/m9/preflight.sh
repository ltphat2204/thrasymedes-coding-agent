#!/usr/bin/env bash
# Offline only: invokes production CLI/TUI against deterministic loopback data.
# No login, catalog, live inference, private cases, or acceptance authorization.
set -euo pipefail
umask 077
if [[ $# != 3 ]]; then
  echo 'usage: preflight.sh BINARY SHA256 EVIDENCE_DIR' >&2
  exit 2
fi
binary=$1
sha=$2
evidence=$3
if [[ $binary != /* || ! -x $binary || ${#sha} != 64 ]] || [[ $(shasum -a 256 "$binary" | awk '{print $1}') != "$sha" ]]; then
  echo 'artifact SHA-256 mismatch (absolute executable path and exact hash required)' >&2
  exit 1
fi
if [[ $(uname -s) != Darwin || $evidence != /* ]]; then
  echo 'intended macOS host and absolute external evidence directory required' >&2
  exit 1
fi
root=$(cd "$(dirname "$0")/../.." && pwd -P)
# Resolve existing symlink ancestors before interpreting .. or missing children.
# Only ENOENT is tolerated; permissions, dangling links and loops fail closed.
evidence=$(node - "$evidence" <<'NODE'
const { lstatSync, realpathSync } = require('node:fs');
const { join } = require('node:path');
let destination = '/';
for (const part of process.argv[2].split('/')) {
  if (!part || part === '.') continue;
  const next = `${destination}/${part}`;
  try { lstatSync(next); }
  catch (error) {
    if (error.code !== 'ENOENT') throw error;
    destination = join(destination, part);
    continue;
  }
  destination = realpathSync.native(next);
}
process.stdout.write(destination);
NODE
)
case "$evidence/" in "$root/"*) echo 'evidence must stay outside the source workspace' >&2; exit 1;; esac
mkdir -p "$evidence/fixtures"
cd "$root"
export M9_PREFLIGHT_BINARY="$binary" M9_PREFLIGHT_SHA256="$sha" M9_PREFLIGHT_EVIDENCE="$evidence/fixtures"
export GOPROXY=off GOSUMDB=off GOTOOLCHAIN=local
# Deliberately bounded set. Unsupported Responses-wire tests are NOT silently
# relabeled as custom-route evidence. Every selected subprocess is hash checked.
pattern='^TestAutoWrite|^TestDelegatedWriterScopeApprovalAndAttribution$|^TestRun(AppliesOnlyTheReviewedEditAndContinues|DeniedEditDoesNotAuthorizeTheNextProposal|BlocksEditsWithoutUsableInteractiveApproval)$|^TestTUI(StreamsProductionTurnAndRestoresTerminal|ExactFocusedApprovalAndDenial|StaleAndCanceledRequestsNeverApply|StopCancelsActiveCheckAndStaysInSession|StopCancelsFocusedApprovalWithoutApplyingOrExiting|ExitWaitsForCanceledCheckDrain|ResumeDurableEditPreservesUserSentinelWithoutReplay|ResumeMissingEditResultIsUnknownAndNeverReplayed|BUG04OfflineRehearsal|WorkflowExactReviewDenialUsesHeldSession|WorkflowStaleReviewedApprovalNeverChangesHeadIndexOrGate|WorkflowExactApprovalCommitsOnlyReviewedWork|WorkflowEditConsentAndPushInputCannotAuthorizeCommit)$'
printf 'binary=%s\nsha256=%s\nprofile=m9-offline (custom loopback Chat Completions; no live identity)\nharness_revision=%s\n' "$binary" "$sha" "$(git rev-parse HEAD)" > "$evidence/run.txt"
go test ./cmd/thras -run "$pattern" -count=1 -v -timeout=240s > "$evidence/safety.log" 2>&1
node --test evals/bug-04/regression.test.mjs > "$evidence/oracle-regression.log" 2>&1
if [[ $(shasum -a 256 "$binary" | awk '{print $1}') != "$sha" ]]; then
  echo 'artifact SHA-256 mismatch after tests' >&2
  exit 1
fi
if grep -q -- '--- SKIP:' "$evidence/safety.log"; then
  echo 'required preflight scenario skipped; blocked' >&2
  exit 1
fi
printf 'Offline checks passed; operator/profile confirmation and separately authorized ticket 12 remain required.\n'
