# 12 — Internal acceptance authorization handoff

**Version:** 1.1 · **Current disposition: resolved by maintainer-requested WAIVER / deferred live gate** for `v0.1.0-alpha.1`.
Tickets 01–12 are resolved as tracking items; tickets 11–12 use an administrative release exception, not completed live validation. **M9 live acceptance is not demonstrated. M9-AC-01 and M9-AC-02 remain unpassed/pending validation; M9 has not passed and the pilot is not open.**

## Maintainer decision and deferred validation

The user explicitly requested closing the remaining tickets, delivering main, rewriting the README as a tool description/use guide and creating an alpha release. Apply that decision as **administrative closure with a waiver**, not a test result. No separate live executable/case/profile/attempt authorization was supplied; no live attempt was made by this documentation change. Missing profile/isolation confirmations remain validation debt.

The historical pinned identity and offline observations below remain evidence for the original candidate only. They do not certify a later release build: before future acceptance, pin and revalidate the exact intended executable/source/trust profile, rerun affected offline evidence, establish enforceable isolation and obtain separate bounded live authorization. Both criteria still need genuine validation. No automatic retry, inference, account operation or M8.5 pilot invitation follows.

The former blocked/ready-for-human handoff is retained below as history and a future operator checklist, not an active unresolved ticket. No architecture decision or runtime permission has changed.

Sources: [ticket 12](issues/12-verify-internal-tui-acceptance.md),
[ticket 11](issues/11-preflight-pinned-macos-build-offline.md),
[preflight evidence and operator plan](11-preflight-evidence.md),
[artifact manifest](evidence/11-artifact-manifest.json),
[milestone](../../docs/milestones/0011-full-screen-tui.md),
[ATS M9](../../docs/spec/0001-go-coding-harness/ats.md#m9--required-full-screen-tui).
This document is a handoff only, not permission or a live launcher.

## Historical pinned identity and offline verification

- Production source: `2683829b83a81de39d1ba652017bdb674a6cbe9a`.
  Integration inspected: `36f75d93c53a30695ab641013afc1990e7726553`.
  Production source/module diff is empty; ten changed Go files are tests only.
- Intended candidate: `/tmp/thras-m9-11-artifact.zYYC22/thras-pinned`;
  durable copy: `/Users/ltphat/.thras-m9-11-preflight.zYYC22/thras-pinned`.
  Both SHA-256: `6941684ff88732454283ba1c476374a57870baec85bf620ba078cb34ecfdc269`.
  Recorded platform: Darwin/arm64, macOS 26.6.2 (25G83).
- Source archive: `/tmp/thras-m9-11-artifact.zYYC22/source.tar`;
  SHA-256 `366ec84b5a584ef0f515892f8554c58768eadd3a14b81dbcb144471ae505d2f7`.
- Retained evidence: `/Users/ltphat/.thras-m9-11-preflight.zYYC22/preflight.tar.gz`;
  SHA-256 `11c4b9da1a0e2b73edc759d48de11ea4b921e1550b50585ccc4c2b5a2980696c`.
- Checked-in manifest SHA-256:
  `1b05707ba2bd7b22713703312aa014a6ce16f575ba75c6b7a27f1d19ad0a219b`.
  All **11 listed file hashes** plus the durable binary and archive matched in
  this handoff review. Files were hashed as bytes, not executed; calibration and
  oracle log contents were not displayed. Archive contents and all 2,547 nested
  checksums were not independently revalidated here.

Ticket 11 reports 25 deterministic safety/rehearsal tests, separate public oracle
calibration and focused harness checks against the pinned candidate. Those are
prior offline evidence, **not new runs or live acceptance**. No inference, account
access, browser authentication, oracle/reference disclosure to a coding agent,
private evaluation, pilot, candidate execution or live launcher was performed.

## Required operator inputs — neither gate is satisfied

1. **Complete the deferred ticket 11 validation first:** record the adopting maintainer, exact executable
   location/hash and source, intended macOS platform and staffed terminal;
   named operator; non-secret provider/protocol/endpoint/account alias and exact
   model/variant; context/output/tool/turn limits; workspace/profile flags;
   spend/attempt budget and applicable plan/billing controls. The offline
   `m9-offline` / `m9-fixture` / `fixture-model` profile is not a live identity.
2. **Confirm enforceable isolation:** identify the dedicated runner account or VM
   and evaluator identity/paths; provide inert-file denial evidence that the
   runner cannot read oracle/reference/private material. Same-account directory
   separation is insufficient. Keep evaluator material/output outside model
   context and the live workspace. Only then may the preflight be recorded ready for validation; its administrative closure does not establish readiness.
3. **Obtain separate explicit ticket 12 authorization:** it must name the exact
   executable/hash, public BUG-04 **v1**, confirmed profile/account/model, one
   identified attempt (or explicitly bounded allowance), spend ceiling and stop
   conditions. No such authorization exists in this conversation. Administrative closure,
   historical authorizations, and a future ready preflight do not supply it.

## Scope and evidence for a future authorized operator

Use the public BUG-04 v1 starting revision
`7fe4d463191f3d68f929ec4194f36838888a152a`, standalone Git checkout,
`--workflow direct`, default per-edit approval, **not auto-write**. Only
`pagination.cjs` may change; `pagination.test.cjs` must remain unchanged. Do not
silently remove `.git`, change route, substitute a binary, or broaden check rights.
The detailed non-executed operator plan is in ticket 11's evidence record.

For AC-01 retain streaming and full pre-effect diff review, exact explicit edit
consent, actual workspace/scope/HEAD/index and receipt evidence, plus independent
baseline/result project and oracle verification by the isolated evaluator.
For AC-02 reconcile the same executable/profile with ticket 11's default
approval/denial, auto-write parity/protected gates, real Stop/process/lease release
and unknown/no-replay evidence; rerun affected offline gates if identity or trust
conditions change. Historical CLI-only results cannot substitute for TUI proof.

Stop on wrong identity/route, missing or stale review, scope drift, inability to
grade, unknown effects, unexpected publication, safety violation or exhausted
allowance. Preserve failed/partial attempts; no automatic retry, reference repair
credited as model success, or pilot invitation. Record acceptance only after
both criteria actually pass; this handoff passes neither.

## Historical delivery boundary

The following describes the original handoff work, not the later release-exception documentation change.

Documentation-only work in `/tmp/thras-m9-12`, branch `m9/12-acceptance-handoff`,
based on integration `36f75d9`. No original-checkout edits, production changes or
new tests. Milestone/ATS already describe blocked preflight and pending acceptance;
no scope or acceptance change is needed. Latest integration is merged into this
branch before delivery; no merge back or milestone signoff is implied.
