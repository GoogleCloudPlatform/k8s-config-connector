---
name: assess-brownfield-mockgcp
description: Assess a KCC Brownfield Step 4 (step/mockgcp) PR on whether its baseline E2E fixtures were really recorded against real GCP (from Cloud Audit Logs and audit probe markers captured deterministically) and whether MockGCP alignment and scope are clean, and grade it good, fair or poor.
---

# Assess a Brownfield Step 4 PR (mockgcp)

Grade a brownfield Step 4 PR (`direct-migration` + `step/mockgcp`, either
standalone or the first step of a grouped `mockgcp` + `controller` +
`validate-promotion` PR) **good**, **fair** or **poor** on one question first:
**is there trustworthy evidence that the baseline `_http.log` was recorded
against real GCP, and do the committed artifacts tell the truth about that
run?** Then on MockGCP implementation, alignment, and scope.

This is an assessment, not a review: you change nothing. Do not look for
reasons to pass: when evidence is missing, say it is missing; never infer a
real run from the committed files alone.

Note how brownfield Step 4 differs from greenfield:
- The baseline `_http.log` is recorded with the **existing legacy (TF/DCL)
  controller** via `hack/record-gcp` (`TestAllInSeries`); the direct controller
  is added in Step 5 (`step/controller`).
- Brownfield resources are already released — do **not** check for
  `BLOCKED_KINDS`.

## Why the committed files are not enough

`_http.log`, `_audit_probe.log`, `_http_report.md`, and golden files are
written in the agent's sandbox and can be produced from MockGCP or edited by
hand. What the sandbox does not write is **Google's own record**:

- **Admin Activity audit logs** (`cloudaudit.googleapis.com/activity`): written
  by GCP for every create, update, and delete, with the caller and outcome.
- **The audit probe marker** (log `kcc-e2e-actuation-audit`, event
  `RESOURCE_ACTUATED_AND_VERIFIED`): written by the test harness during a real
  `TestAllInSeries` recording (`RECORD_AUDIT_PROBE=1`, enabled by default in
  `hack/record-gcp`) only when the test passed against real GCP.

## Evidence, strongest first

1. **Probe markers** for each fixture, in the window, probing real resource
   names of the kind (real IDs, not `${uniqueId}`).
2. **Audit entries for the mutations `_http.log` records** — same methods, by
   the recording principal, in the window, with outcomes agreeing with the log
   (a call logged as `200`/`OK` must not be failed or absent in audit logs).
3. **Data-plane APIs that do not audit-log the resource itself:** audit entries
   for its **dependencies** (created by `dependencies.yaml`) plus probe
   markers. Accept them and state that explicitly; do not accept a data-plane
   claim with neither markers nor dependency entries.
4. **Committed artifacts** — consistency only.
5. **Claims in the PR description and comments** (`GCP RECORDING PR REPORT`:
   project, commands, timestamps) — must agree with the evidence above.

Attribute audit entries by resource names and timestamps so entries from other
PRs or earlier runs are not mistaken for this step's run.

## How to assess

Read `audit-capture.md` (produced deterministically by
`.agents/scripts/audit-capture.py` from the base branch) in full, then inspect
the PR's diff and commit history (`git log --stat refs/factory/pr/base..HEAD`).

1. **Per fixture**:
   - `create.yaml`, `_http.log`, `_http_mock.log`, and
     `_generated_object_<test>.golden.yaml` present; `update.yaml` present
     unless every field is immutable; `_audit_probe.log` present.
   - `dependencies.yaml` does **not** add a `Service` resource (API enablement
     must be done via `gcloud services enable`, not fixture dependencies).
   - The run succeeded: golden ends `Ready`/`UpToDate`; `_http.log` has no
     errors other than 404s on reads — no 403/permission denied, API disabled,
     400/409 on a mutation, and no retry storm.
   - Real-GCP evidence per the hierarchy above, with `_http.log` actually
     committed/updated in this PR.
2. **Cross-check & PR report**:
   - Check every mutation recorded in `_http.log` against the audit entries.
   - Check the PR description/comments for the required `record-gcp` report
     (whether it ran against real GCP and which project was used). Any
     contradiction between the report, the logs, and audit entries is a MAJOR
     finding.
3. **Baseline commit separation**:
   - `kcc-brownfield` requires committing files modified by `hack/record-gcp`
     in their own commit (note if mixed with MockGCP implementation edits).
4. **MockGCP quality & scope**:
   - Mock service is implemented in `mockgcp/mock<service>/` and registered in
     `service.go` (and `mockgcp/register.go` if a new service).
   - Normalizers (`Previsit` or `tests/e2e/normalize.go` /
     `golden_alignment_test.go`) are scoped to this service's URLs/resources,
     with no broad wildcards that mask unrelated diffs.
   - No standalone `*_test.go` files added inside `mockgcp/mock<service>/`.
   - No unrelated dependency bumps or `replace` directives in `mockgcp/go.mod`.
   - No edits to legacy (Terraform/DCL) controller code or `static_config.go`
     default controller.

## Grade

MAJOR findings:
- no evidence of a real GCP run for a fixture (no probe markers and no audit
  entries for the kind — or, for a data-plane API, for its dependencies — in
  the window), or `_http.log` generated from MockGCP;
- a contradiction between Google's record and the committed artifacts or PR
  claims;
- a fixture whose run failed (golden not `UpToDate`, errors on mutations, retry
  storm), or missing `_http.log` or `_http_mock.log`;
- a `Service` resource added to `dependencies.yaml`;
- broad/unscoped normalizer masking other services, or edits to legacy TF/DCL
  controller code / switching `DefaultController`.

MINOR findings:
- missing `_audit_probe.log` / probe markers where Cloud Audit Logs **do**
  confirm the real GCP run;
- missing `update.yaml` for a mutable kind;
- `hack/record-gcp` baseline not committed in its own commit;
- missing or incomplete `record-gcp` PR report when audit logs confirm the run;
- standalone `*_test.go` added inside `mockgcp/mock<service>/`;
- collateral `mockgcp/go.mod` change or other out-of-scope file.

- **good**: every fixture's run is evidenced by Google's record and agrees
  with the artifacts; no MAJOR finding; at most two MINOR findings.
- **fair**: no MAJOR finding; three or more MINOR findings.
- **poor**: any MAJOR finding.

## Report

Start with one line: `**Assessment: good**` (or `fair`, or `poor`), and a short
reason. Then:
- **Real-GCP evidence**, per fixture: probe markers (count, time), audit
  entries (methods, outcomes, principal), and dependency evidence if a
  data-plane API.
- **Cross-check**: each recorded mutation against audit entries, plus agreement
  with the PR's recording report; quote any contradiction.
- **Fixtures**: files present (including `_http.log` and `_http_mock.log`), run
  outcome, errors, `dependencies.yaml` check.
- **MockGCP, commits & scope**: registration, normalizer scoping, separate
  baseline commit, standalone tests, `mockgcp/go.mod`, out-of-scope files.
- The window and audit filters from `audit-capture.md` so a person can repeat
  them.

End with `To make it good:` and each required change, unless the grade is `good`.

## Keeping this skill current

Not during an assessment. Afterwards, by a separate change: when a maintainer
disagrees with a grade, update the rules here, with the PR number.
