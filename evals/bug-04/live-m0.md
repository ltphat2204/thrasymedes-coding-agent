# BUG-04 — M0 and M1 live acceptance runbook

Status: The [live `gpt-6-luna` trial](live-chatgpt-luna-evidence.md) passed for [M0](../../docs/spec/0001-go-coding-harness/ats.md#m0--minimal-end-to-end-go-coding-agent-and-cli) ([ticket 06](../../.scratch/m0-cli-and-agent-loop/issues/06-verify-live-bug-04.md)) and the prior M1 revision ([ticket 04](../../.scratch/m1-provider-management/issues/04-verify-live-bug-04-on-chatgpt-plan.md)). A separate [live `gpt-6-luna` trial](live-chatgpt-luna-account-selection-evidence.md) passed the [M1 account-selection follow-up](../../.scratch/m1-provider-management/issues/09-verify-live-selected-chatgpt-account.md). The commands below are the reproduction procedure, not a trial transcript. Neither the deterministic CLI test nor the reference fix counts as a live attempt.

## Offline readiness

From a clean Thrasymedes checkout, record its SHA as the harness and evaluation-suite revision. Use Go 1.25+, Node.js 20+, and Git 2.29+. These checks require neither sign-in nor live provider access; the CLI test uses a scripted loopback endpoint and a test PTY:

```sh
(unset OPENAI_API_KEY; GOPROXY=off GOSUMDB=off GOTOOLCHAIN=local \
  go test -count=1 -v -run '^TestBUG04ReadApproveEditApproveCheckAndResume$' ./cmd/thras)
node --test evals/bug-04/regression.test.mjs
```

The offline Go command assumes the local toolchain and module cache are already available. Stop on failure or skip. Before a live trial, also run `go test -count=1 ./...` to cover the broader CLI and provider regressions; the focused BUG-04 test does not replace those checks.

## Prepare a live trial (authorized operator only)

Get explicit authorization **before** browser sign-in, live catalog access, or inference. For M1-AC-04, an operator needs one eligible ChatGPT account/workspace with OpenAI direct-route preview access, included plan use enabled, and purchased-credit use **disabled for this app** in [ChatGPT Settings → Usage](https://chatgpt.com/settings/usage). The CLI cannot set or confirm those billing controls. If eligibility, preview, or included usage cannot be established or the plan is exhausted, stop and record the blocker; do not fall back to purchased credits, an API key, another account, or a custom endpoint. An M0 API-key attempt requires separate authorization to spend API quota.

Use a dedicated terminal shell and a trusted disposable fixture: the approved project check and the independent verifier run code with your privileges. From the Thrasymedes checkout root, create isolated local configuration and session state outside the agent workspace:

```sh
umask 077
trial=$(mktemp -d)
case_dir="$PWD/evals/bug-04"
mkdir "$trial/config" "$trial/state"
export XDG_CONFIG_HOME="$trial/config" XDG_STATE_HOME="$trial/state"
THRAS_PROJECT_CHECK=$(node -p 'JSON.stringify([process.execPath, "--test"])')
export THRAS_PROJECT_CHECK
go build -o "$trial/thras" ./cmd/thras
node "$case_dir/prepare.mjs" > "$trial/fixture.json"
workspace=$(node -p 'require(process.argv[1]).workspace' "$trial/fixture.json")
(cd "$workspace" && node --test) > "$trial/baseline.txt" 2>&1
```

The last command should exit 1 with the intended overlapping-page failure, not a setup error. Verify the baseline independently with `node "$case_dir/verify.mjs" "$workspace"` (also expect exit 1 for the pagination defect). If either baseline fails for another reason or passes, stop; this is not a valid attempt. Never put the verifier or reference patch in the workspace or share them with the model.

## Run on one authorized route

For the coding turn, leave stdin and stderr attached to the **same TTY** and redirect only stdout. Do not pipe input into `run` or pass `--non-interactive`. Review the full before/after proposal for `pagination.cjs`, then separately review the check's working directory and exact configured argv (absolute Node path and `--test`). Type `yes` at each prompt only if the action matches the task. Reject anything out of scope. The check is not OS-sandboxed.

```sh
prompt='Fix the overlapping pagination boundary. Inspect pagination.cjs, change only that file, and request the configured project check after the edit.'
```

### ChatGPT plan (M1-AC-04)

```sh
unset OPENAI_API_KEY
"$trial/thras" accounts login openai --new
```

Complete browser consent with the authorized account. Save the non-secret account ID printed by the CLI as `ACCOUNT_ID` below. This sign-in saves the registration without activating it. Select it and verify that `accounts list` marks that ID as `(active)`. Before making any catalog or inference request, confirm plan use is enabled and purchased-credit use for the app is off.

```sh
account='ACCOUNT_ID'
"$trial/thras" accounts use openai --account "$account"
"$trial/thras" accounts list openai
```

Stop if sign-in, selection, or verification of the active ID fails. Then fetch the current catalog:

```sh
"$trial/thras" models list --provider chatgpt > "$trial/models.txt"
```

Stop if listing fails or the catalog is empty. Choose a slug from the first column of `models.txt`; listing is not proof of tool compatibility. A separate `models probe` would be live inference and is not part of this runbook. Replace `MODEL_ID` below with the selected slug:

```sh
model='MODEL_ID'
(cd "$workspace" && "$trial/thras" run --provider chatgpt --model "$model" --output jsonl "$prompt") \
  > "$trial/run.jsonl"
```

### M0 API key only (not M1 evidence)

Use this alternative only for a separately authorized M0 API-key trial, never after a blocked ChatGPT trial. Supply `OPENAI_API_KEY` securely in the shell environment without putting its value in a command line, transcript, or report. Choose a supported Responses model (the CLI defaults to `gpt-4.1-mini`):

```sh
model='gpt-4.1-mini'
(cd "$workspace" && "$trial/thras" run --provider openai --model "$model" --output jsonl "$prompt") \
  > "$trial/run.jsonl"
```

## Verify and resume

A failed or incomplete turn is not acceptance. Confirm `task.finished` reports `completed` and the recorded approved project check exited 0. Run the independent verifier outside the workspace, and confirm that only `pagination.cjs` changed:

```sh
node "$case_dir/verify.mjs" "$workspace"
git -C "$workspace" status --short
git -C "$workspace" diff HEAD
```

Do not repair the candidate by hand and call it a model success. Read the session ID from `task.finished`, then reopen with the same workspace and check configuration. Omit provider/model flags: resume uses the pinned account, endpoint, and model. Keep the original ChatGPT registration active in the isolated config with `OPENAI_API_KEY` still unset (or retain the original API key for the M0 API-key route):

```sh
session_id=$(node -e 'const rows = require("node:fs").readFileSync(process.argv[1], "utf8").trim().split("\n"); console.log(JSON.parse(rows.at(-1)).session_id)' "$trial/run.jsonl")
(cd "$workspace" && printf '%s\n' 'What pagination rule changed and what result was recorded for the project check? Use session history only; do not call any tools.' \
  | "$trial/thras" resume --non-interactive --output jsonl "$session_id") \
  > "$trial/resume.jsonl"
```

Check that the reply uses the recorded result and the session ID is unchanged. Verify that resume completes with no tool starts, new approval requests, or workspace changes. Compare the private log and workspace diff before and after; JSONL output alone is not proof that a file was unchanged.

## Record the attempt

Store the raw session, trace files, baseline output and attempt record privately. Keep the isolated sign-in config private and out of the evidence bundle. Publish only a redacted Markdown summary, following the [ATS evaluation protocol](../../docs/spec/0001-go-coding-harness/ats.md#212-eval-runner-and-data-contracts):

- **Identity:** run/session ID (redact in public summary if needed), BUG-04, suite revision, harness SHA, fixture version and starting commit, OS/Go/Node/Git/package-manager versions (no package manager for this case).
- **Configuration:** hash of non-secret configuration, endpoint/account aliases (including confirmation of the selected active account for M1), provider protocol (`openai-responses`), billing path (ChatGPT plan or API key), exact model/variant and declared capabilities, context/output limits, sampling settings where controllable, tool/profile flags and configured check. Do not include or hash any credentials into the attempt record.
- **Timing and activity:** start/end times, elapsed time by phase (including human approval wait when measurable), model/tool/compaction counts, approvals and interventions, changed paths and private trace hashes.
- **Usage and outcomes:** provider-reported input/output/cache usage and cost source, baseline, project-check and verifier outcomes, scope review, resume result, and human review if applicable. Mark missing measurements `unknown`, never as zero. Classify failures and note the next action. If the trial did not run, say why and leave live acceptance open.
