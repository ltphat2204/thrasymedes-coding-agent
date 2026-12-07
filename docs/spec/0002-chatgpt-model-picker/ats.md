# ATS-0002 — Signed-in ChatGPT model picker

Status: offline verification complete; standalone/live validation not claimed · Version: 1.1 · Evidence: integrated revision `529c26d`

Source: [PRD-0002](prd.md) · [M9.1](../../milestones/0013-tui-startup-and-saved-default-routes.md) · [ADR 0026](../../adr/0026-load-chatgpt-catalog-on-model-selection.md).

The user-confirmed production-entrypoint executable PTY seam was run with fake account/browser adapters, deterministic catalog HTTP responses, independent stores/journal inspection and operation counters. MC-01–MC-07 are supported offline on one compiled test executable; this is not a released/installed standalone catalog pass, live acceptance or milestone signoff. See [ticket 03 evidence](../../../.scratch/chatgpt-model-picker/evidence/03-integrated-picker.md) for scenario-level observations, commands, executable hash and limits. No real login, OpenAI catalog call, probe or inference was performed.

| ID | Observable scenario and required evidence | PRD stories | M9.1 mapping |
|---|---|---|---|
| MC-01 | Both startup entrypoints reach a visible ChatGPT list after fake login or remembered-account model-selection entry. Opening `/provider` alone makes no request; selecting ChatGPT loads its list. Direct saved/explicit route startup bypasses the picker. Verify exact account/endpoint request provenance. | 1–3, 15, 25 | AC-02/03/05 |
| MC-02 | Arrow through several models including a non-first row; show ID and available name, keep highlight visible over a long list and resize, exclude non-listable models. Enter reviews exactly the highlighted ID without completing/saving/opening. No Model ID input in ChatGPT model selection. | 4–7, 14, 18 | AC-02/04/05 |
| MC-03 | Controlled delayed catalog displays loading and ignores selection/submission; redraw, resize and navigation do not duplicate requests. Empty/error shows safe feedback and Retry/Back. One explicit Retry creates one fresh request; no cached substitution, manual fallback or automatic retry. | 8–14, 24 | AC-02/06 |
| MC-04 | Back during loading/list/error returns to the appropriate route menu; switch route/account while responses are delayed and reject stale results. Account drift before review/save/open fails closed. Exit cancels/joins and restores the terminal; no unsolicited browser or account rotation. | 13, 15–17, 26 | AC-03/05/06 |
| MC-05 | Independently prove abandoning selection leaves defaults/current journals unchanged and initial setup creates no resources. Complete setup saves then opens; `/provider` Save as default does not repin/open, and Open new session does not save or inherit authority. Preserve exact route across restart/resume. | 18–21, 28 | AC-04/05/06 |
| MC-06 | API-key and custom routes retain current manual input and no automatic catalog requests. CLI catalog behavior remains unchanged. Existing approvals, leases, current-session failure handling and saved-route precedence regressions pass. | 22–23, 25, 28 | AC-01/02/05/06 |
| MC-07 | Catalog labels and failures containing credential/control-sequence canaries cannot leak secrets or inject terminal actions into UI/artifacts. Counters distinguish permitted discovery/ordinary same-account renewal from forbidden inference/probe/browser activity. Listed models are not advertised as capability-verified. | 11, 17, 24, 27 | AC-03/06 |

## Integrated offline outcomes

All seven rows above have bounded offline support in [the integrated reconciliation](../../../.scratch/chatgpt-model-picker/evidence/03-integrated-picker.md#scenario-level-reconciliation). Setup and provider PTYs passed three repetitions using the same compiled executable, and its whole command suite passed from `cmd/thras`; the full Go suite and targeted race runs also passed. The evidence retains an initial wrong-working-directory whole-executable failure and the corrected run, records explicit skips, and distinguishes source-reviewed security properties from tested canaries.

Historical startup/provider PTYs alone do not establish MC acceptance; the cited runs were newly executed on integrated revision `529c26d`. No new product defect or scoped behavioral coverage gap requiring a TDD slice was identified. Remaining limits include standalone-release catalog validation, live services, Linux, whole-repository race execution, exhaustive security analysis and independent fresh review. No M9 waiver, live gate, pilot status, milestone pass or release status changes here.
