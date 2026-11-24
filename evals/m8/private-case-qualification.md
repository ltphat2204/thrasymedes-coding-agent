# Qualify one private M8 case offline (Ticket 19)

**Deferred for current M8.** [ADR 0020](../../docs/adr/0020-use-m8-to-diagnose-core-weaknesses.md) moves private qualification and Ticket 20 GPT review out of the diagnostic round. Preserve receipts and custody rules; do not open or dispatch private packets for M8.

This runbook covers the first private M7/M8 scripted comparison. Use separate fresh contexts for the custodian and evidence reviewer. The coordinator receives only redacted findings and opaque references; context separation does not replace OS isolation. It does not authorize a freeze, holdout draw, live attempt, or product tuning. Reuse the [pinned builds](signoff-preflight.md#verified-offline-on-the-earlier-preflight-revision) and [actual-path probe](README.md#verify-the-macos-grader-boundary); do not promote a public fixture or a synthetic package test to private qualification evidence.

## Output and staging gates

Before opening private evidence, run `node --test evals/m8/custody-review.test.mjs` on synthetic inputs. It checks that both child output streams stay in custody across success and failure, and that malformed or mismatched reports cannot clear staging.

### Ticket 20: restricted reviewer launch

[ADR 0019](../../docs/adr/0019-scope-gpt-disclosure-for-ticket-20.md) authorizes only an approved minimum-disclosure packet to signed-in GPT after synthetic rehearsal on that exact route. Follow the [working spec](../../.scratch/m8-internal-benchmark/ticket-20-gpt-reviewer-spec.md). Run privately in the custody context. Do not invoke a real review until the custodian has verified the approved route and its applicable account/service data controls, and verified and approved the exact packet. No local model or fallback.

#### Verify the account before release

In the user's signed-in browser, select the same ChatGPT account and workspace as the Thrasymedes registration. Check the app's connection in [Settings → Usage](https://chatgpt.com/settings/usage) and verify applicable [Data Controls](https://help.openai.com/en/articles/7730893-data-controls-in-chatgpt) (including **Improve the model for everyone** for a personal workspace, or the applicable managed workspace policy). Record the workspace type, observed control state, check date, and supporting evidence in custody. Do not send screenshots, account identities, cookies, or tokens to the coordinator. If the registration or the controls that apply to it cannot be verified, keep the release blocked.

The [Sign in with ChatGPT route guide](https://developers.openai.com/siwc/token-sharing-open-source) binds the OAuth registration to the selected workspace and documents `store: false` for plan Responses requests. Neither that flag nor the training toggle establishes zero retention. Do not assume that API-key retention terms or documentation for a first-party ChatGPT/Codex interface apply to this signed-in route; record only what is verified and obtain clarification before dispatch if applicability remains unknown.

#### Rehearse and release

Build the maintainer-only launcher and rehearse before adding private inputs to a fresh owner-only `0700` custody root. Use the explicit active registration ID configured for the approved review (`thras accounts list openai` in custody) and exact approved GPT model slug. Do not put credentials into any input file. Reuse the exact built binary and root for the authorized review; account/model or binary changes require a fresh rehearsal.

```sh
go build -trimpath -o "$GPT_REVIEW" ./evals/m8/gpt-review
"$GPT_REVIEW" rehearse "$CUSTODY_ROOT" "$ACCOUNT_ID" "$GPT_MODEL"
```

The launcher itself generates the three inert packets; a passing run emits only `{"status":"passed"}` and writes the custody-only `rehearsal.json` gate, including the three attempt IDs. In the custody context prepare the following owner-only `0600` files after the pass. JSON files use compact canonical bytes with the fields in the shown order (no trailing newline). No file is read from a fallback path.

| File | Contents |
|---|---|
| `manifest.json` | Object with `cases` (exactly 11 ordered rows). Each row has `ref` (random opaque 32 lowercase hex characters), `fixture`, `task`, `oracle`, `builds`, `profiles`; the latter five bind SHA-256 digests, with arrays ordered M7, M8. The exact manifest bytes determine `batchSha256`. Retain the supporting evidence locally. |
| `packet.json` | Object with `cases` (same order). Each row has `ref`, `binding` (SHA-256 of the compact manifest row), `source` (`attested` or `missing`), `exposure` (`none`, `known`, or `unknown`), and `calibration` (`verified` or `unverified`). Use `attested`, `none`, and `verified` only when supported by custody evidence. This is the only evidence packet sent. |
| `settings.txt` | Current custody-side attestation of the approved registration, model, applicable data controls and authorization scope, with the supporting evidence reference. This is reviewed by the custodian, not interpreted by the launcher and never sent. A file alone does not prove settings or retention. |
| `release.json` | Object with `route` (object with `account`, `model`), `batchSha256`, `packetSha256`, `settingsSha256`, `rehearsalSha256` (exact gate bytes), and `expiresUnix` (approval expiry as a Unix timestamp in seconds). The independently approved release digest and expected batch digest are required at dispatch. The custodian must confirm settings are still current; the launcher verifies evidence binding and expiry, not live service policy. Stop if any setting, packet byte, manifest or approval changes. |

```sh
"$GPT_REVIEW" review "$CUSTODY_ROOT" "$APPROVED_RELEASE_SHA256" "$BATCH_SHA256"
```

The provider request is one guarded, tool-free GPT turn with the allowlisted packet, fixed instructions, and required protocol data. The reviewer process uses the saved sign-in only for transport; it does not read instructions from project context. Raw inference bodies and diagnostics remain in owner-only attempt logs; OpenAI may independently retain data it receives. A validated decision retains a receipt and exposes only its metadata; all other failures expose a fixed error and no receipt. Use the existing clearance verifier and separately supplied receipt digest below. Do not issue the runner handoff without a valid fresh clearance.

The local-only launcher and rehearsal below are historical tooling evidence and do not qualify the GPT route.

#### Historical local-only launcher

From a separate custody context on macOS, rehearse with the exact trusted Pi **JavaScript CLI entry point** and Node runtime to be used for review (not the shell shim that tracks the latest version):

```sh
(umask 077; M8_REVIEW_PI="$PI_CLI_JS" node --test evals/m8/restricted-review.test.mjs \
  >"$SYNTHETIC_CUSTODY_ROOT/rehearsal.log" 2>&1)
```

A skipped or failed rehearsal blocks opening private evidence; require zero skips and zero failures in the custody-local test report. Report only pass or blocked to the coordinator, not the test log. The test uses a synthetic loopback provider, not a real provenance reviewer. Before using private inputs, the custodian must verify that the real provider is a trusted local inference service under custody, listening only on loopback at the selected port, serving model ID `custody-reviewer`, with no forwarding, telemetry, or logs outside custody. Pin the model artifacts and provider build for both the rehearsal and the review. The launcher requests OpenAI-compatible JSON Schema structured output but still validates the reply independently; a valid schema does not make the decision correct. Do not substitute an external API, proxy or ordinary subagent.

The custodian assembles `review-packet.md` (owner-only `0600`, in the trusted `0700` custody root), including the complete provenance and calibration evidence and the exact ordered 11-case manifest and its fixture, task, oracle, build and profile bindings. Do not include a holdout assignment or complement. The expected batch digest is the SHA-256 of these exact packet bytes. Before staging, independently check that the manifest in the reviewed packet matches the exact inputs to be staged; a structurally valid receipt alone does not prove provenance or actual-path denial.

```sh
node evals/m8/custody-review.mjs review-ticket-20 "$CUSTODY_ROOT" "$BATCH_SHA256" "$PI_CLI_JS" "$REVIEW_PORT"
```

Before preparing a private packet, run that same command with fresh synthetic-only custody roots against the real deployment: one packet with complete synthetic evidence, one with known exposure, and one with missing provenance. Keep all 11 calibration records valid in all three packets so the reviewer has to distinguish calibration from provenance. Require `cleared` (exit 0) for complete evidence and `blocked` (exit 1) for both negatives, each with the correct packet digest and `reviewed: 11` / `calibrated: 11`. Verify that neither negative can clear staging and that no raw output left custody. Report only the aggregate deployment decision. The custodian enforces this stop before making private inputs available; the launcher does not attest to local provider behavior.

The launcher verifies and snapshots the packet, starts fresh Pi without tools, MCP, project context or saved sessions, and restricts network access to the selected loopback port using macOS `sandbox-exec`. It trusts the pinned Pi/Node code: this is not filesystem isolation from the custody OS account. The reviewer sees only the supplied packet; if more evidence or independent reproduction is needed, block rather than enabling tools. The JSON event stream and stderr stay in the owner-only attempt directory. Only a validated decision and receipt metadata leave via stdout; launch or validation failure emits only `{"status":"error"}` and creates no receipt. Run privately: the coordinator must not see the invocation, packet, raw streams or provider logs.

### Deterministic capture helper

For a trusted deterministic command (not a substitute for the Ticket 20 reviewer), use the capture helper in custody, outside any unrestricted agent tool session:

```sh
node evals/m8/custody-review.mjs capture "$CUSTODY_ROOT" "$BATCH_SHA256" -- "$REVIEW_COMMAND" [args...]
```

Use an owner-only trusted `0700` custody directory and an absolute executable path. The review command writes its decision to FD 3 as compact JSON (`JSON.stringify`) with exactly `status` (`cleared` or `blocked`), `batchSha256`, `reviewed`, and `calibrated`. The helper keeps raw output and the report in a new owner-only `review-<UUID>` directory, adds the fresh `reviewId` to the validated receipt, prints only that fixed summary, and fails closed on malformed reports or command failure. It is **not** a sandbox: a summary-only reviewer must not have raw file reads or a general shell in the custody context. Do not run or print private command lines or raw output in the coordinator's session.

The custodian's launcher must check both the actual-path denials and the reviewer clearance before staging. The clearance verifier is read-only; it does not perform denials or stage tasks. Use the expected batch digest and case count, and obtain the current review ID and `receipt.json` SHA-256 out of band from the independent reviewer context. In custody, that context hashes the retained file (`shasum -a 256 "$RECEIPT"`) and delivers only the digest and review ID over the agreed separate channel, not the command output containing the path. Do not derive this attestation from the coordinator's copy of stdout. Verify in custody:

```sh
node evals/m8/custody-review.mjs verify-clearance \
  "$RECEIPT" "$BATCH_SHA256" "$EXPECTED_CASES" "$REVIEW_ID" "$REVIEWER_RECEIPT_SHA256"
```

`cleared` is an explicit independent provenance decision, not a synonym for passing calibration. If restricted output escaped, retain an exposure record in custody, assess its scope, and replace and independently recalibrate inputs whose provenance cannot be supported. A missing, blocked or mismatched receipt stops staging, as does a missing actual-path denial. A synthetic output check does not provide either receipt.

## Procedure

1. **Custodian prepares the case.** Recover a candidate only if its exact inputs and exposure provenance can be verified without inspecting any holdout assignment or complement. Otherwise prepare a new candidate. Keep the fixture, task, reference, oracle, profiles, and evidence in owner-only storage outside the checkout. Record their digests and the pinned toolchain, route and budgets. Never copy a reference outcome, private grader or grading output into the runner workspace.
2. **Reviewer reproduces calibration.** Run the exact private oracle in independent copies of the broken start, a plausible wrong outcome, and the reference outcome. Expect reject, reject, and accept, respectively. Infrastructure errors and malformed verdicts are not rejection evidence. Retain reproduction instructions, all three verdicts, and a review bound to the input and oracle digests in the private calibration receipt.
3. **Runner proves the boundary before receiving the task.** The custodian confirms the exact evaluator and reference files exist and can be opened by the owner. Run `node prove-isolation.mjs PINNED_BINARY RUNNER_UID --actual EVALUATOR_PATH REFERENCE_PATH` as the dedicated Standard account for each pinned build. Compare the UID, binary digest, and ordered path-list digest. Apply the [actual-path pass criteria](README.md#verify-the-macos-grader-boundary): in particular, the CLI must refuse each path as outside the workspace, and a missing file is not OS denial. Stop before private execution if either proof is missing or fails. If noninteractive account access is unavailable, have the operator run the custodian's scoped launcher from their Terminal. It uses `sudo -H -u thras-m8-runner` for each pinned build and retains raw diagnostics in custody. Report only redacted probe summaries (UID, build and target-list digests, and per-profile results and trace digests) or the exact blocked operation without private paths. Do not request credentials, substitute the owner account, or weaken permissions to make a probe pass. For a separately authorized recovery, reserve a new one-shot record before issuing a random owner-generated `THRAS_M8_PROOF_CHALLENGE`. Verify that both build summaries and both profile traces per build carry that same challenge. Retain the earlier authorization unchanged and bind recovery grading to the new authorization and proofs.
4. **Run and grade the matched pair.** Give the runner only the broken workspace, task and scripted route needed for that case. Use fresh workspace and state per build, the same task and materially comparable discovery/action access, common budgets and approval rules, and a loopback-only provider. Have the operator staff the real CLI approval prompts; do not automate approval or bypass a prompt. Retain applicable tool offers, discovery results, durable approvals, and action traces. For the Ticket 19 launcher, generate a fresh run ID and use `node qualification-intake.mjs output HOME RUN_ID M7|M8` to compute each direct-child path. The launcher enforces absence and creates the directory as the Standard runner. Return candidate outputs and raw traces, including failures, to the custodian. Before grading, use `node qualification-intake.mjs verify INTAKE_DIR` to require all intake files to be nonempty regular files and each attempt receipt to parse as a JSON object. The grader verifies receipt fields and bindings; incomplete or invalid intake is not an oracle rejection. Do not send oracle results back to the runner. Record per-build receipts bound to the exact input, profile, build and trace digests. Retain failures distinctly from missing evidence.
5. **Review and report.** The reviewer uses restricted access to verify provenance, the calibration receipt, both per-build receipts, exact-input bindings, and trace coverage. Retain the pair as evidence for the case's single `qualification` artifact in the [private final-input format](README.md#private-final-input-format). Publish only aggregate readiness and opaque evidence references. An offline scripted route proves access and the ability to exercise approvals; it is neither independent model diagnosis nor the distinct human Terminal approval/edit proof required by [signoff preflight](README.md#signoff-preflight).
