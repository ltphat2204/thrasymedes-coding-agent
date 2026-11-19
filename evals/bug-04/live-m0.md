# BUG-04 — M0 live acceptance runbook

Status: not run. This runbook is for [ticket 06](../../.scratch/m0-cli-and-agent-loop/issues/06-verify-live-bug-04.md) and [M0-AC-01 through M0-AC-03](../../docs/spec/0001-go-coding-harness/ats.md#m0--minimal-end-to-end-go-coding-agent-and-cli). The [M1 subscription-backed trial](../../docs/milestones/0002-provider-management.md#acceptance-criteria) can use the same fixture and verifier. Neither the deterministic CLI test nor the reference fix counts as a live attempt.

## Before spending anything

Get explicit authorization for the live attempt. Choose one billing path:

- **ChatGPT plan (once M1 sign-in is implemented; required for M1-AC-04):** Leave `OPENAI_API_KEY` unset. Sign in, enable plan use, and disable purchased-credit use for this app in [ChatGPT usage settings](https://developers.openai.com/siwc/token-sharing-open-source/profiles-and-sessions). List live models for the signed-in account and choose one for the trial. Stop if plan use is unavailable or exhausted; do not switch billing paths.
- **M0 API key (existing path):** Use only if separately authorized to spend API quota. Set `OPENAI_API_KEY` without putting it in a command line, transcript, or report, and choose a supported Responses model (the CLI defaults to `gpt-4.1-mini`).

Run from a clean Thrasymedes checkout; record its SHA as the harness and evaluation-suite revision. Use Go 1.25+, Node.js 20+, and Git 2.29+. Use only a trusted disposable fixture: the approved project check and the independent verifier run code with your privileges.

In a terminal, keep stdout redirected to private files but leave stdin and stderr attached to the same terminal. From the Thrasymedes checkout root:

```sh
go test -count=1 ./...
node --test evals/bug-04/regression.test.mjs
umask 077
trial=$(mktemp -d)
case_dir="$PWD/evals/bug-04"
mkdir "$trial/state"
export XDG_STATE_HOME="$trial/state"
THRAS_PROJECT_CHECK=$(node -p 'JSON.stringify([process.execPath, "--test"])')
export THRAS_PROJECT_CHECK
go build -o "$trial/thras" ./cmd/thras
node "$case_dir/prepare.mjs" > "$trial/fixture.json"
workspace=$(node -p 'require(process.argv[1]).workspace' "$trial/fixture.json")
(cd "$workspace" && node --test) > "$trial/baseline.txt" 2>&1
```

The last command should exit 1 with the intended overlapping-page failure, not a setup error. Verify the baseline independently with `node "$case_dir/verify.mjs" "$workspace"` (also expect exit 1 for the pagination defect). If either baseline fails for another reason or passes, stop; this is not a valid attempt. Never put the verifier or reference patch in the workspace or share them with the model.

## Run and verify

For the planned ChatGPT route, use the built trial binary to sign in and list models, then add `--provider chatgpt --model MODEL_ID` to the `run` command below. Resume should use the same pinned connection and model; neither custom round-robin nor another login is part of this trial.

```sh
(cd "$workspace" && "$trial/thras" run --output jsonl \
  'Fix the overlapping pagination boundary. Inspect pagination.cjs, change only that file, and request the configured project check after the edit.') \
  > "$trial/run.jsonl"
node "$case_dir/verify.mjs" "$workspace"
git -C "$workspace" status --short
git -C "$workspace" diff HEAD
```

Review the proposed edit and exact check command separately and approve only those two actions if they match the task. Confirm the recorded project check exited 0, the independent verifier passed, and only `pagination.cjs` changed. Reject anything out of scope. Do not repair the candidate by hand and call it a model success. Read the session ID from `task.finished`, then reopen with the same workspace, model route, and check configuration:

```sh
session_id=$(node -e 'const rows = require("node:fs").readFileSync(process.argv[1], "utf8").trim().split("\n"); console.log(JSON.parse(rows.at(-1)).session_id)' "$trial/run.jsonl")
(cd "$workspace" && printf '%s\n' 'What pagination rule changed and what result was recorded for the project check? Use session history only; do not call any tools.' \
  | "$trial/thras" resume --non-interactive --output jsonl "$session_id") \
  > "$trial/resume.jsonl"
```

Check that the reply uses the recorded result and the session ID is unchanged. Verify that resume completes with no tool starts, new approval requests, or workspace changes. Compare the private log and workspace diff before and after; JSONL output alone is not proof that a file was unchanged.

## Record the attempt

Store the raw session, trace files, baseline output and attempt record privately. Publish only a redacted Markdown summary, following the [ATS evaluation protocol](../../docs/spec/0001-go-coding-harness/ats.md#212-eval-runner-and-data-contracts):

- **Identity:** run/session ID (redact in public summary if needed), BUG-04, suite revision, harness SHA, fixture version and starting commit, OS/Go/Node/Git/package-manager versions (no package manager for this case).
- **Configuration:** hash of non-secret configuration, endpoint/account aliases, provider protocol (`openai-responses`), billing path (ChatGPT plan or API key), exact model/variant and declared capabilities, context/output limits, sampling settings where controllable, tool/profile flags and configured check. Do not include or hash any credentials into the attempt record.
- **Timing and activity:** start/end times, elapsed time by phase (including human approval wait when measurable), model/tool/compaction counts, approvals and interventions, changed paths and private trace hashes.
- **Usage and outcomes:** provider-reported input/output/cache usage and cost source, baseline, project-check and verifier outcomes, scope review, resume result, and human review if applicable. Mark missing measurements `unknown`, never as zero. Classify failures and note the next action. If the trial did not run, say why and leave live acceptance open.
