# M9 offline artifact preflight

This is **not** a live task launcher, M9 acceptance, or pilot authorization. See
[ticket 11](../../.scratch/m9-full-screen-tui/issues/11-preflight-pinned-macos-build-offline.md)
and its [readiness record](../../.scratch/m9-full-screen-tui/11-preflight-evidence.md).
Only public BUG-04 v1 and deterministic provider fixtures are used.

Run on the intended macOS host with an already built, retained executable:

```sh
bash evals/m9/preflight.sh /absolute/path/to/thras EXACT_SHA256 /external/evidence/directory
```

The runner fails before execution on a missing/mismatched identity, canonicalizes
the evidence destination before creating artifacts, and forbids an in-source
evidence directory (including `..`, symlink ancestors and nonexistent children).
It uses the existing Node runtime's native filesystem resolution; only missing
components are tolerated. Permission errors, dangling links and symlink loops
fail closed. It disables Go module downloads, runs the bounded production-process
safety selection, rejects required skips, and rehashes the candidate afterward.
Do not run the entire Go suite with `M9_PREFLIGHT_*` set: the wire-fixture adapter
deliberately supports only the selected scenarios.
Ordinary tests remain unchanged when those variables are absent.

`cmd/thras/pinned_preflight_test.go` substitutes the **process**, not the app or
Tool Broker: each command verifies the supplied file's SHA-256 and invokes its
ordinary main with real CLI arguments (no Go test dispatcher). The offline
profile is an explicitly configured custom Chat Completions endpoint on numeric
loopback, account alias `m9-fixture`, route `m9-offline`, model `fixture-model`,
fake env credential, fresh isolated HOME/config/state. Existing scripted
Responses fixtures are adapted at their external wire boundary. The candidate's
real custom-provider adapter, streaming decoder, app, broker, worker and
CLI/TUI code run normally. The route's loopback origin remains stable across
resume; only the deterministic server behind it changes. Ambient credentials,
config and proxies are dropped; non-loopback HTTP(S) uses a dead proxy. This is
not evidence of live ChatGPT identity, authentication, billing, or protocol
qualification. Scripted usage/cost is not live usage/cost evidence.

The retained fixtures include journal/checkpoint receipts, workspace/Git state
and TUI PTY streams. Check child processes are controlled fixture programs,
launched by the **candidate's** real project-check implementation. Those helper
processes and the Go assertion runner are not the candidate executable and are
not represented as such.

BUG-04 runs from the pinned standalone Git baseline, default edit mode,
`--workflow direct`, no brokered project check (Git boundary). The evaluator runs
`node --test` and `verify.mjs` independently from outside the agent workspace.
Oracle output and the reference are never sent to the scripted provider. This
rehearsal is not model success; the provider proposes a known public fix.
Calibration uses separate baseline/reference copies, never the agent copy.
No claim of dedicated-account/VM separation follows from directory separation.

Runner and identity fail-closed regressions:

```sh
node --test evals/m9/preflight.test.mjs
go test ./cmd/thras -run '^TestPinnedArtifact' -count=1
```

Keep raw artifacts outside Git. Publish only non-secret identities, hashes,
results, scope, limitations and operator handoff. No historical test binary or
historical M8 live result is evidence for the supplied executable.

## Supplemental Standards P3 — final integration verification

The clean integration at `36f75d9` received the docs-only ticket 12 handoff
`fa574997` by a no-fast-forward merge (`541efa0`). The supplemental runner fix
was then verified at the existing shell-runner seam, in disposable fixture
checkouts: absolute `..`, an external symlink into source, and that symlink with
a nonexistent child all reproduced artifact creation **before** the fix. A
second red/green check covers an unsearchable directory followed by `..`, so
normalization cannot erase a permission error. All four now refuse before any
artifact or test launch. Node reports **7 selftests passed, no skips**.

The final bounded preflight passed **25 top-level production-process tests**
(31.196s, no skips) and **7 public-oracle regressions**, using the unchanged
retained candidate `/Users/ltphat/.thras-m9-11-preflight.zYYC22/thras-pinned`,
SHA-256 `6941684ff88732454283ba1c476374a57870baec85bf620ba078cb34ecfdc269`,
verified before and after execution. The focused `^TestPinnedArtifact` tests
also passed. No production source/module diff from `2683829`, rebuild or repin.

Raw evidence remains outside Git at
`/Users/ltphat/.thras-m9-final-review.oGu7U8/`: `runner-selftests-final.log`,
`pinned-identity-tests.log`, `preflight-final.log`, and `pinned-offline-final/`.
The successful destination itself used an external symlink plus
`missing/../pinned-offline-final`, exercising valid external canonicalization.
Final safety-log SHA-256:
`a5a7bb025e2e2680c015217c96b3c834feb3851a48016e5e91480e548b3b97dd`;
final oracle-regression-log SHA-256:
`7fcc41ffae409733170c5f4eced245327b15b15be61bd147550aac373b4013a9`.
`run.txt` records merge HEAD `541efa0`; `runner-sources.sha256` pins the working
runner/test contents committed with this note. Earlier successful logs remain
separate. No live/account/private evaluation was performed; no retained evidence,
branches or worktrees were deleted. Tickets 11–12 remain blocked and M9
acceptance/pilot remain unauthorized.
