---
name: assess-brownfield-validate-promotion
description: Assess a KCC Brownfield Step 6 (step/validate-promotion) PR - standalone or the final step of a grouped PR - on real-GCP TestMigrationToDirect evidence (Cloud Audit Logs), 0-write direct takeover/re-reconciliation, clean _migration_diffs.json, and any controller fixes or carried-over grouped-PR findings, grading it good, fair or poor.
---

# Assess a Brownfield Step 6 PR (validate-promotion)

Grade a brownfield Step 6 PR (`direct-migration` + `step/validate-promotion`,
either standalone or the final head of a grouped `mockgcp` + `controller` +
`validate-promotion` PR) **good**, **fair** or **poor** on:

1. **Real-GCP migration evidence:** was `TestMigrationToDirect` really run
   against real GCP (from Cloud Audit Logs, not committed files alone) for
   every eligible fixture of the kind?
2. **Clean 0-write takeover:** did the direct controller adopt the
   legacy-created resource in Phase 3 and re-reconcile it in Phase 4 with zero
   writes and no takeover diffs in `_migration_diffs.json`?
3. **Controller fixes, freshness & grouped-PR completeness:** are any
   comparison fixes idiomatic and fresh, is `DefaultController` still legacy,
   and (on a grouped PR) are all earlier step findings resolved?

This is an assessment, not a review: you change nothing. Do not look for
reasons to pass: if a service was allowlist-gated or credential-restricted and
only tested on MockGCP, grade it **poor** so a human decides — never auto-merge
unverified promotion validation. For workflow details, see
[`solve-migration-diff-issues`](../solve-migration-diff-issues/SKILL.md).

## Note on audit probe markers

`TestMigrationToDirect` (`tests/e2e/migration_test.go`) does **not** emit
`kcc-e2e-actuation-audit` probe markers or `_audit_probe.log`. **Do not** count
the absence of probe markers in `step/validate-promotion` as a finding.

Real-GCP evidence for `step/validate-promotion` is **Admin Activity audit
logs** (`cloudaudit.googleapis.com/activity`):
1. Audit entries in the `step/validate-promotion` window showing the Phase 1
   legacy creation (and cleanup deletion, where audit-logged) of the resource
   by the recording principal, agreeing with
   `_http_migration_phase1_legacy_create.log`.
2. For **data-plane APIs** that do not audit-log the resource itself: audit
   entries for its **dependencies** (created by `dependencies.yaml`) in the
   `step/validate-promotion` window. State this explicitly; do not accept a
   data-plane claim with no dependency audit entries either.
3. Absence of unexpected update/patch mutations for the resource during the
   takeover run that would contradict 0-write Phase 3 and Phase 4 logs.
4. Agreement with the PR's `GCP RECORDING PR REPORT` (project, exact commands,
   timestamps).

**Grouped PR timing check:** On a grouped PR carrying earlier steps
(`step/mockgcp`, `step/controller`), `audit-capture.py --migration` widens the
window to cover all fixture commits. Check audit entry timestamps against the
`step/validate-promotion` issue's `created_at` and the migration artifact
commit dates (using `audit-capture.json` if needed) so earlier `mockgcp` or
`controller` runs are **not** mistaken for the `TestMigrationToDirect` run.

## How to assess

Read `audit-capture.md` (produced deterministically by
`.agents/scripts/audit-capture.py --migration` from the base branch) in full,
then inspect the PR's diff, all fixtures of the kind, and (if grouped) earlier
`**PR assessment (brownfield ...)**` comments on the PR.

### 1. Fixture coverage & migration artifacts

- Find **all** fixtures for the kind under
  `pkg/test/resourcefixture/testdata/basic/`. Every fixture whose `create.yaml`
  does **not** contain `alpha.cnrm.cloud.google.com/reconciler: direct` is
  eligible and must be covered (check for skipped eligible fixtures, not only
  the fixtures modified in the PR).
- For each eligible fixture:
  - `_http_migration_phase1_legacy_create.log`,
    `_http_migration_phase3_direct_takeover.log`,
    `_http_migration_phase4_direct_re-reconciliation.log`, and
    `_migration_diffs.json` are present.
  - `_http_migration_phase2_legacy_re-reconciliation.log` may be absent or
    empty if the legacy controller makes no HTTP/gRPC requests on re-reconcile.
  - `_migration_diffs.json` parses cleanly.
  - No error responses in any phase log (404 on reads aside where expected).

### 2. Real-GCP evidence & cross-check

- Confirm Cloud Audit Log entries exist for each eligible fixture's
  `TestMigrationToDirect` run in the `step/validate-promotion` window and agree
  with Phase 1 mutations and the PR's recording report.
- Confirm mock-only logs were not checked in as real-GCP migration golden logs.
- Check for any unexpected update/patch mutations in audit logs contradicting
  0-write Phase 3/4 logs (account for separate runs/earlier attempts by
  resource name and timestamp).

### 3. Zero-write takeover & `_migration_diffs.json`

- `_http_migration_phase3_direct_takeover.log` and
  `_http_migration_phase4_direct_re-reconciliation.log` must contain **zero
  writes** (only `GET`, read-only gRPC `/Get`/`/List`, or the explicit
  read-only POST exceptions in `tests/e2e/migration_test.go`:
  `:getSyncAuthorization`, `/listNetworkEndpoints`, `/listPerInstanceConfigs`).
- `_migration_diffs.json` must contain **no** `"isNewObject": false` blocks for
  the direct controller. If an `"isNewObject": false` block exists solely from
  Phase 2 legacy re-reconciliation (`controller` is `tf`/`dcl`) and Phase 3/4
  are confirmed 0-write, verify and record it as a MINOR finding rather than
  MAJOR.

### 4. Controller fixes, freshness & ratcheting

- **Freshness:** check whether `pkg/controller/direct/` changed after the last
  migration artifact commit. If the controller changed after recording, the
  migration logs are stale.
- **Ratcheting:** verify the kind is not excluded in `ShouldTestRereconiliation`
  (`tests/e2e/ratcheting.go`). If this step removed the exclusion as a Step 0
  make-up, confirm `TestAllInSeries` was also re-validated.
- **Comparison fixes (if `pkg/controller/direct/` changed in this step):** uses
  `common.CompareBrownfieldSpec` / `common.CompareBrownfieldSpecAndLabels`
  (rather than hand-writing custom diffing/defaulting), names parameters
  `actual` and `desired` (not `a` and `b`), and does **not** introduce unmasked
  raw `a.actual` comparisons.
- **Default controller kept legacy:** `DefaultController` in
  `pkg/controller/resourceconfig/static_config.go` must remain the legacy
  controller (this step validates promotion readiness; it does not flip the
  default).
- **Commits & scope:** when a controller fix was made, baseline diagnosis was
  ideally committed separately. No stray migration logs for unrelated fixtures
  or out-of-scope edits.

### 5. Grouped PR carry-over (final PR grade)

When this PR also carries `step/mockgcp` and/or `step/controller` (or Group 1
steps in an ungated grouped PR), this assessment produces the **final grade for
the entire PR** that `auto-merge` acts on:
- Read all earlier `**PR assessment (brownfield ...)**` comments on the PR (and
  check the full `git diff refs/factory/pr/base...HEAD`).
- For every finding raised in an earlier assessment on this PR, check whether
  it is still present at `HEAD`.
- Carry forward every still-unresolved finding (at its original MAJOR/MINOR
  weight) into this grade so a prior `fair` or `poor` is never silently
  upgraded to `good`. Note explicitly which prior findings were fixed vs remain
  open.

## Grade

MAJOR findings:
- any eligible fixture of the kind skipped, missing required migration
  artifacts (`phase1`, `phase3`, `phase4`, or `_migration_diffs.json`), or
  unparseable `_migration_diffs.json`;
- no Cloud Audit Log evidence of a real-GCP `TestMigrationToDirect` run for an
  eligible fixture in the `step/validate-promotion` window (or mock-only
  fallback, including due to allowlist/credential restrictions);
- a contradiction between Cloud Audit Logs and the migration logs or PR claims
  (including unexpected update mutations during the final takeover run);
- any unexpected write in Phase 3 (`direct_takeover`) or Phase 4
  (`direct_re-reconciliation`), or non-404 error responses in migration phase
  logs;
- any `"isNewObject": false` block in `_migration_diffs.json` for the direct
  controller (or an unexplained takeover diff);
- `DefaultController` switched to `direct` in `static_config.go`, or unmasked
  raw `a.actual` comparison introduced in a controller fix;
- any unresolved MAJOR finding carried over from an earlier step on a grouped
  PR.

MINOR findings:
- `pkg/controller/direct/` changed after the last migration artifact commit;
- resource still excluded in `ShouldTestRereconiliation`
  (`tests/e2e/ratcheting.go`), or Step 0 make-up removal without `TestAllInSeries`
  re-validation;
- controller comparison fix hand-writes custom diffing instead of
  `common.CompareBrownfieldSpec` / `common.CompareBrownfieldSpecAndLabels`, or
  uses ambiguous parameter names (`a`/`b` instead of `actual`/`desired`);
- legacy-only (`tf`/`dcl`) Phase 2 `"isNewObject": false` entry where Phase 3
  and Phase 4 are confirmed 0-write;
- missing or incomplete `GCP RECORDING PR REPORT` when audit logs confirm the
  run, or missing separate baseline commit when a controller fix was needed;
- stray migration logs in unrelated fixture directories or other out-of-scope
  file changes;
- any unresolved MINOR finding carried over from an earlier step on a grouped
  PR.

- **good**: every eligible fixture has real-GCP audit evidence, clean 0-write
  Phase 3/4 logs, and no direct takeover diffs; no MAJOR finding; at most two
  MINOR findings.
- **fair**: no MAJOR finding; three or more MINOR findings.
- **poor**: any MAJOR finding.

## Report

Start with one line: `**Assessment: good**` (or `fair`, or `poor`), and a short
reason. Then:
- **Fixture coverage & migration artifacts**: all fixtures for the kind
  (eligible vs direct-annotated), files present, Phase 1–4 call/write counts,
  errors.
- **Real-GCP evidence (`step/validate-promotion` window)**, per fixture: audit
  entries (methods, outcomes, principal, timestamps vs `step/validate-promotion`
  issue creation), dependency evidence if a data-plane API, and cross-check
  against Phase 1 and PR report. (Note that `TestMigrationToDirect` does not
  emit probe markers.)
- **Takeover diffs (`_migration_diffs.json`)**: total blocks and any
  `isNewObject: false` entries.
- **Controller fixes, freshness & ratcheting**: commit order, comparison
  helper usage, `DefaultController` kept legacy, `ratcheting.go` status.
- **Scope & grouped carry-over**: out-of-scope files; on grouped PRs, status of
  each finding from prior `mockgcp` / `controller` assessments.
- The window and audit filters from `audit-capture.md` so a person can repeat
  them.

End with `To make it good:` and each required change, unless the grade is `good`.

## Keeping this skill current

Not during an assessment. Afterwards, by a separate change: when a maintainer
disagrees with a grade, update the rules here, with the PR number.
