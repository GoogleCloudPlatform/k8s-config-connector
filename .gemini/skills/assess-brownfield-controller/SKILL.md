---
name: assess-brownfield-controller
description: Assess a KCC Brownfield Step 5 (step/controller) PR on BOTH fresh real-GCP evidence for the direct controller (from Cloud Audit Logs and audit probe markers captured deterministically) and brownfield controller invariants plus legacy-vs-direct diff parity, and grade it good, fair or poor.
---

# Assess a Brownfield Step 5 PR (controller)

Grade a brownfield Step 5 PR (`direct-migration` + `step/controller`, either
standalone or a grouped PR also carrying `step/mockgcp`) **good**, **fair** or
**poor** on **both**:

1. **Fresh real-GCP evidence:** did the new **direct controller** actually run
   against real GCP in this step (from Cloud Audit Logs and audit probe markers,
   not from committed files alone and not merely reusing `step/mockgcp`'s
   earlier legacy recording), and do the committed artifacts tell the truth
   about that run?
2. **Brownfield controller invariants & diff parity:** does the direct
   controller preserve legacy behavior (clean `.diff` files, 0-write steady
   state), keep the legacy controller as `DefaultController`, and follow KCC
   brownfield controller rules?

This is an assessment, not a review: you change nothing. Do not look for
reasons to pass: when evidence is missing, say it is missing. For the review
checklist, see
[`reviewgen-brownfield-controller`](../reviewgen-brownfield-controller/SKILL.md)
and
[`kcc-direct-controller-logic-brownfield`](../kcc-direct-controller-logic-brownfield/SKILL.md).

## Evidence hierarchy (real-GCP run)

When `ReconcilerTypeDirect` is added to `SupportedControllers` in
`pkg/controller/resourceconfig/static_config.go`, `hack/record-gcp`
(`TestAllInSeries`) automatically overrides to run the direct controller.

1. **Probe markers** (`kcc-e2e-actuation-audit`, event
   `RESOURCE_ACTUATED_AND_VERIFIED`) for each fixture, in the `step/controller`
   window, probing real resource names.
2. **Admin Activity audit logs** (`cloudaudit.googleapis.com/activity`) for the
   mutations `_http.log` records, by the recording principal, in the
   `step/controller` window, with outcomes agreeing with `_http.log`.
3. **Data-plane APIs that do not audit-log the resource itself:** dependency
   audit entries plus probe markers. Do not accept a data-plane claim with
   neither.
4. **Committed artifacts** — consistency only.
5. **PR description / comment claims** (`record-gcp` project, commands, times)
   — must agree with the evidence above.

**Grouped PR timing check:** On a grouped PR carrying both `step/mockgcp` and
`step/controller`, `audit-capture.py` widens the window to cover all fixture
commits in the PR. Verify by timestamp (using the `step/controller` issue's
`created_at`, commit history, and `audit-capture.json` if needed) that real-GCP
evidence exists for the **`step/controller` run** — audit entries from the
earlier `step/mockgcp` (legacy controller) run alone do **not** satisfy Step 5.
On an ungrouped PR, if `audit-capture.md` shows `none in PR` for `_http.log`
commits and no audit entries in the controller issue's window, the controller
was only tested against MockGCP (MAJOR finding).

## How to assess

Read `audit-capture.md` (from `.agents/scripts/audit-capture.py` on the base
branch) in full, then inspect the PR's code, `static_config.go`,
`tests/e2e/ratcheting.go`, `.diff` files, and (if grouped) any earlier
`**PR assessment (brownfield mockgcp)**` comment on the PR.

### 1. Real-GCP evidence & freshness

- Per fixture: `create.yaml`, `_http.log`, `_http_mock.log`, and
  `_generated_object_<test>.golden.yaml` present; `update.yaml` present unless
  every field is immutable; `_audit_probe.log` present.
- Golden ends `Ready`/`UpToDate`; `_http.log` has no errors other than 404s on
  reads and no retry storm.
- Fresh real-GCP evidence in the `step/controller` window per the hierarchy
  above; cross-check every recorded mutation and PR claim against audit logs.
- **Freshness:** check whether `pkg/controller/direct/` changed after the last
  `_http.log` recording commit.

### 2. Legacy-vs-direct diff analysis & zero-write steady state

- While the legacy controller is still active, side-by-side `.diff` files must
  be present and inspected for all non-direct-only fixtures (`_http.diff` /
  `_http_mock.diff`, `_final_object.diff`, and `_exported_object.diff` when
  export is present).
- Acceptable diffs: Identity v2 / `externalRef`, improved condition messages,
  native SDK request details with identical semantics.
- **Regressions (MAJOR):** dropped fields in HTTP request payloads, missing
  `status` attributes previously exposed by the legacy controller, or spurious
  `PATCH`/`PUT` writes during steady-state re-reconciliation.
- **Ratcheting:** verify the resource is **not** excluded in
  `ShouldTestRereconiliation` in `tests/e2e/ratcheting.go`.

### 3. Brownfield controller invariants

- **Default controller kept legacy (MAJOR if violated):** in
  `pkg/controller/resourceconfig/static_config.go`, `DefaultController` must
  remain the legacy controller (`Terraform`/`DCL`), with `ReconcilerTypeDirect`
  only added to `SupportedControllers`. No
  `cnrm.cloud.google.com/default-controller=direct` label added.
- **Proto diffs & update masks:** uses `common.CompareBrownfieldSpec` /
  `common.CompareBrownfieldSpecAndLabels` (or properly masked comparison). Must
  **not** compare raw `a.actual` (or its sub-messages/maps/slices) directly
  against `desiredPb` via `proto.Equal` or `reflect.DeepEqual` when `a.actual`
  contains output-only or unmapped fields. Populates `UpdateMask` from diff
  paths when required by the API.
- **Structured reporting:** calls `structuredreporting.ReportDiff(ctx, report)`
  in `Update` before submitting an update.
- **LRO wait:** operations returning a Long Running Operation call
  `op.Wait(ctx)` before proceeding.
- **Mandatory status population on Create and Update:** populates full status
  (`ObservedState`, and `ExternalRef` if supported) on both `Create` and all
  `Update` paths (including no-diff / no-op branches, e.g. when `!diffs.HasDiff()`
  or `len(paths) == 0`). Returning `return nil` without setting status on no-diff
  paths breaks resource acquisition and takeover (`TestAcquire`).
- **Adapter & client structure:** `Adapter` stores `desired *krm.<Kind>` (not
  the proto/API struct, and no premature mapping in `AdapterForObject`). Uses
  the official GAPIC REST client constructor (`New*RESTClient`) instead of gRPC
  where available. Labels (if supported) are reconciled from `metadata.labels`
  rather than `spec.labels`.

### 4. Scope & grouped PR carry-over

- In the controller step, do not patch `mockgcp/` inline to mask a controller
  discrepancy, and do not add stray `*_controller_test.go` files or unrelated
  changes.
- **Grouped PR carry-over:** if this PR also includes `step/mockgcp`, read any
  prior `**PR assessment (brownfield mockgcp)**` comment and inspect the
  `mockgcp/` diff. Count any still-unresolved `mockgcp` finding in this grade
  so a prior `fair` or `poor` finding is never silently upgraded to `good`.
  (A finding clearly fixed by a later commit in this PR does not carry over.)

## Grade

MAJOR findings:
- no fresh real-GCP evidence for a fixture during the `step/controller` run
  (no probe markers and no audit entries for the kind — or dependencies for a
  data-plane API — in the controller step's window; MockGCP-only verification
  or reusing only `step/mockgcp`'s earlier legacy run);
- a contradiction between Google's record and the committed artifacts or PR
  claims;
- a fixture whose run failed (golden not `UpToDate`, errors on mutations, retry
  storm), or missing `_http.log` / `_http_mock.log` / golden object;
- `DefaultController` switched to `direct` in `static_config.go` (or via KRM
  label);
- missing legacy-vs-direct `.diff` files for active-legacy fixtures, or any
  regression in them (dropped request fields, missing legacy status attributes,
  spurious steady-state `PATCH`/`PUT`);
- unmasked raw `a.actual` comparison with output-only/unmapped fields, or
  missing `op.Wait(ctx)` on an LRO;
- any unresolved MAJOR finding carried over from `step/mockgcp` on a grouped PR.

MINOR findings:
- missing `_audit_probe.log` / markers where Cloud Audit Logs **do** confirm
  the fresh `step/controller` run;
- controller changed after the last `step/controller` `_http.log` recording;
- resource still excluded in `ShouldTestRereconiliation` (`tests/e2e/ratcheting.go`);
- missing `structuredreporting.ReportDiff` in `Update`, hand-rolled comparison
  instead of `common.CompareBrownfieldSpec` (when not an unmasked `a.actual`
  bug), or missing `UpdateMask`;
- `Adapter` storing proto instead of `desired *krm.<Kind>`, premature mapping in
  `AdapterForObject`, or gRPC client used where a GAPIC REST client exists
  without justification;
- missing `update.yaml` for a mutable kind, or missing PR recording report when
  audit logs confirm the run;
- inline `mockgcp/` edit during the controller step, stray
  `*_controller_test.go`, or other out-of-scope file;
- any unresolved MINOR finding carried over from `step/mockgcp` on a grouped PR.

- **good**: every fixture's direct-controller run is evidenced by Google's
  record, invariants and diffs are clean; no MAJOR finding; at most two MINOR
  findings.
- **fair**: no MAJOR finding; three or more MINOR findings.
- **poor**: any MAJOR finding.

## Report

Start with one line: `**Assessment: good**` (or `fair`, or `poor`), and a short
reason. Then:
- **Real-GCP evidence (`step/controller` window)**, per fixture: probe markers,
  audit entries (methods, outcomes, principal, timestamps vs `step/controller`
  issue creation), and dependency evidence if a data-plane API.
- **Cross-check & freshness**: recorded mutations vs audit entries, PR report
  agreement, `_http.log` vs `pkg/controller/direct/` commit dates.
- **Diff analysis & steady state**: `.diff` files checked, regressions or
  acceptable diffs, ratcheting exclusion status.
- **Controller invariants**: `DefaultController` kept legacy, diffing/update
  mask, `structuredreporting.ReportDiff`, LRO `Wait`, `Adapter.desired`, GAPIC
  REST client.
- **Scope & grouped carry-over**: out-of-scope files; on grouped PRs, status of
  any prior `mockgcp` assessment findings.
- The window and audit filters from `audit-capture.md` so a person can repeat
  them.

End with `To make it good:` and each required change, unless the grade is `good`.

## Keeping this skill current

Not during an assessment. Afterwards, by a separate change: when a maintainer
disagrees with a grade, update the rules here, with the PR number.
