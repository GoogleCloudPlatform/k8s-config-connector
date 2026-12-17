---
name: assess-tf-field
description: Assess a KCC field-addition PR (`tf-field` — Terraform-, DCL-, or Direct-default) on whether its E2E fixtures and (for non-alpha CRDs) upgrade backward-compatibility tests were really run against real GCP and tell the truth about those runs - from Cloud Audit Logs and `kcc-e2e-actuation-audit` markers captured deterministically - plus field coverage, omitted/unset-field contract, and patch/controller hygiene, grading it good, fair, or poor.
---

# Assess a Field Addition PR (`tf-field` — Terraform / DCL / Direct)

Grade a field-addition PR **good**, **fair**, or **poor** on two core questions first:
1. **Is there trustworthy evidence from Google's own record (Cloud Audit Logs + `kcc-e2e-actuation-audit` markers) that the E2E fixtures ran against real GCP and the committed artifacts tell the truth about that run?**
2. **For non-alpha CRDs (`v1beta1` or `v1`), is there trustworthy evidence that the upgrade backward-compatibility test ran against real GCP (old controller + old CRD -> kill -> new CRD + new controller) with zero mutating API requests?**

Then verify field coverage, MockGCP alignment on the new field(s), omitted/unset-field contract, freshness, and scope.

This is an assessment, not a code-editing session: you change nothing. Do not look for reasons to pass: when evidence is missing, say it is missing; never infer a real run from committed files alone. For full review checklists, see [`reviewgen-tf-field`](../reviewgen-tf-field/SKILL.md) (TF/DCL) and [`reviewgen-direct-new-field`](../reviewgen-direct-new-field/SKILL.md) (Direct).

## Why the committed files are not enough

`_http.log`, `_audit_probe.log`, `_http_report.md`, and `_generated_object_*.golden.yaml` are written in the agent's sandbox. A copied mock log or hand-edited log can pass self-consistency checks. What the sandbox does not fake is **Google's own record**:

- **Admin Activity audit logs** (`cloudaudit.googleapis.com/activity`): GCP writes one for every create, update, and delete, with the caller and outcome.
- **E2E audit probe markers** (`kcc-e2e-actuation-audit`, event `RESOURCE_ACTUATED_AND_VERIFIED`): written by the E2E test harness during `RECORD_AUDIT_PROBE=1 hack/record-gcp`, naming `testKey` and the real URLs probed.
- **Upgrade backward-compatibility markers** (`kcc-e2e-actuation-audit`, event `COMPAT_UPGRADE_VERIFIED`): written by `hack/tf-compat-test/run.sh --target real` on pass, recording `kind`, `reconciler` (`tf`, `dcl`, or `direct`), `fixture`, `baseSha`, `headSha`, `phase2Start`, `phase2End`, `readCount`, and `mutationCount: 0`.

## Evidence, strongest first

1. **`RESOURCE_ACTUATED_AND_VERIFIED` probe markers** for each added/updated fixture in the window, probing real resource names (real IDs, not `${uniqueId}`).
2. **Cloud Audit Log entries** for the mutations recorded in `_http.log` (and `_http_old_controller.log` for dual-controller resources) — matching methods, recording principal, window, and outcomes.
3. **For non-alpha CRDs (`v1beta1` or `v1`)**: **`COMPAT_UPGRADE_VERIFIED` marker** in `kcc-e2e-actuation-audit` with `mutationCount == 0` and `readCount >= 1`, whose `headSha` matches the PR (or ran after the last TF/DCL/CRD/controller commit), whose `fixture` **omits the newly added field(s)**, AND whose `phase2Start..phase2End` window shows **zero** unexpected Update/Patch entries in Cloud Audit Logs for that test resource! Require the exact reconciler recorded from `reconcile_end` (never accept fallback `default`):
   - For **Direct-default** non-alpha resources (`DefaultController: Direct`): require **`reconciler=direct`**.
   - For **single-controller TF/DCL** non-alpha resources: require **`reconciler=tf`** (when `DefaultController: Terraform`) or **`reconciler=dcl`** (when `DefaultController: DCL`).
   - For **dual-controller** non-alpha resources (`DefaultController: Terraform` or `DCL` with `Direct` in `SupportedControllers`): require markers for **both** the default controller (`reconciler=tf` or `reconciler=dcl`) and the Direct opt-in path (`reconciler=direct`).
4. **Data-plane APIs that do not audit-log the resource itself**: audit entries for `dependencies.yaml` resources plus probe markers are acceptable evidence — state that explicitly. Never accept a data-plane claim with neither markers nor dependency audit entries.
5. **Committed artifacts & PR claims** (recording project, UTC start/end windows, any unset-behavior claims, backward-compat summary) — must agree with the evidence above; any contradiction is a MAJOR finding.

## How to assess

Read `audit-capture.md` (produced deterministically by `.agents/scripts/audit-capture.py` from `refs/factory/pr/base`) in full, then inspect the PR diff (`git diff refs/factory/pr/base...HEAD`):

1. **Controller Mode & CRD Version**:
   - Confirm the Kind exists in `pkg/controller/resourceconfig/static_config.go` with `DefaultController` in `{ReconcilerTypeTerraform, ReconcilerTypeDCL, ReconcilerTypeDirect}`, and note whether it is **Direct-default**, **single-controller TF/DCL**, or **dual-controller** (`DefaultController` is TF/DCL with `Direct` in `SupportedControllers`).
   - Check `spec.versions[].name` in the Kind's CRD under `config/crds/resources/` to determine whether the CRD is **alpha-only** (`v1alpha1` only) or **non-alpha** (`v1beta1` or `v1`).
2. **Per Added/Updated Fixture**:
   - New field(s) are explicitly set in `create.yaml` (and modified in `update.yaml` unless every new field is immutable / `ForceNew: true`).
   - `_http.log`, `_http_mock.log`, `_generated_object_*.golden.yaml`, `_identities.yaml`, and `_audit_probe.log` are present.
   - Golden object ends `Ready=True` / `UpToDate`; `_http.log` has no unexpected mutation failures (4xx/5xx on POST/PATCH/PUT/DELETE) or retry storms.
   - Real-GCP evidence verified per the hierarchy above; every recorded mutation cross-checked against Cloud Audit Logs.
   - `_http.log` vs `_http_mock.log` (or `_http_old_controller.log` vs `_http_old_controller_mock.log`) have **no discrepancies in the newly added field(s)**.
3. **Omitted / Unset Field Contract**:
   - Under KCC's default contract, omitting or removing an optional field from `spec` leaves it unmanaged (preserving the live GCP value is expected). Do **not** record a finding merely because removing a field does not clear it in GCP or lacks an unset warning.
   - If the PR *does* make claims about unset behavior, verify they match the actual TF/DCL schema/expander or Direct controller/mapper and GCP API evidence.
   - If the issue/PR specifically requires explicit unset/clearing semantics, note that it needs separate human design.
4. **Upgrade Backward Compatibility (Non-Alpha CRDs Only)**:
   - Skip only when CRD is `v1alpha1`-only.
   - For `v1beta1`/`v1`: verify the `COMPAT_UPGRADE_VERIFIED` marker in `audit-capture.md` has the exact `reconciler` matching `DefaultController` (`reconciler=tf`, `reconciler=dcl`, or `reconciler=direct` — do **not** accept fallback `default`), `readCount >= 1`, `mutationCount == 0`, matching final code, AND verify Cloud Audit Logs show no unexpected Update/Patch during its `phase2Start..phase2End` window.
   - **Verify the compat fixture omits the new field(s)**: check the `fixture` recorded on the `COMPAT_UPGRADE_VERIFIED` marker (inspect its `create.yaml` directly when in-repo, or verify the compat report confirms the new field(s) were stripped when a `/tmp/...` copy was used). Testing a fixture that sets the newly added field(s) does not validate upgrading existing resources.
   - For **dual-controller** `v1beta1`/`v1` resources (`DefaultController` is TF/DCL and `Direct` is in `SupportedControllers`): also verify a `COMPAT_UPGRADE_VERIFIED` marker with `reconciler=direct` (`readCount >= 1`, `mutationCount == 0`, matching final code, fixture omitting the new field(s)) and zero unexpected Update/Patch in its Phase 2 audit window.
   - Also spot-check for backward-compat pitfalls: TPG empty optional-block flattener bugs (`nil` vs `[{}]`) or unintended `Default:`, DCL missing `ServerDefault: true` / `Empty*` canonicalize / `unstructured` converters, or Direct missing server-default handling / proto3 zero-vs-nil diffs in `Update()`.
5. **Freshness**:
   - Check `audit-capture.md` for `Code changed after the last recording` across `third_party/.../terraform-provider-google-beta/`, `third_party/.../declarative-resource-client-library/`, `config/servicemappings/`, `apis/`, `config/crds/resources/`, `pkg/controller/tf/`, `pkg/krmtotf/`, `pkg/controller/dcl/`, `pkg/dcl/`, `pkg/controller/direct/`, and `go.mod`.
6. **Scope**:
   - Flag test-framework hacks (editing `pkg/test/resourcefixture/golden_alignment_test.go` to hide diffs on new fields, unscoped `Previsit` normalizers), stray `SKILL.md` edits, `heap.prof`, or unrelated fixture `.diff` files.

## Grade

MAJOR findings:
- Kind not found in `static_config.go`, unintended `DefaultController` flip, or breaking CRD schema change to existing fields;
- no evidence of a real-GCP run for an added/updated fixture (no probe markers and no Cloud Audit Log entries for the kind or dependencies in the window);
- a contradiction between Google's record and committed logs or PR claims;
- a fixture whose run failed (golden not UpToDate, mutation errors, retry storm, or missing `_http.log`);
- new field(s) not covered in `create.yaml`, or real vs mock HTTP logs disagree on the newly added field(s);
- **for non-alpha CRDs (`v1beta1`/`v1`)**: missing real-GCP upgrade backward-compatibility evidence (`COMPAT_UPGRADE_VERIFIED` marker / Phase 2 audit confirmation) with the exact expected `reconciler` (`tf`, `dcl`, or `direct` matching `DefaultController` — never fallback `default`) — or, on dual-controller TF/DCL kinds, missing `reconciler=direct` upgrade compat evidence — OR the `COMPAT_UPGRADE_VERIFIED` fixture does not omit the newly added field(s) — OR `mutationCount > 0` during Phase 2 upgrade reconcile;
- test-framework hack masking discrepancies on the new field (e.g. modifying `golden_alignment_test.go`).

MINOR findings:
- no `_audit_probe.log` / `RESOURCE_ACTUATED_AND_VERIFIED` marker where Cloud Audit Logs do confirm the E2E run (recorded without `RECORD_AUDIT_PROBE=1`);
- no `update.yaml` covering a newly added mutable field;
- inaccurate or unsubstantiated claims about unset behavior in the PR description;
- provider/CRD/controller code changed after the last `_http.log` recording;
- minor out-of-scope file or missing `_http_report.md`.

- **good**: every fixture's real-GCP run (and non-alpha backward-compatibility upgrade test) is evidenced by Google's record and agrees with the artifacts; no MAJOR finding; at most two MINOR.
- **fair**: the real-GCP run is evidenced, with no MAJOR finding, but has three or more MINOR findings (or partial fixture evidence).
- **poor**: any MAJOR finding.

## Report

Start with one line: `**Assessment: good**` (or `fair`, or `poor`) and a concise reason (also note CRD maturity: alpha-only vs non-alpha, and whether critical-infra human review applies). Then include:
- **Real-GCP E2E evidence**, per added/updated fixture: markers (count, time), audit entries (methods, outcomes, principal), and dependency evidence if data-plane.
- **Cross-check**: each recorded mutation against Cloud Audit Logs; quote any contradiction.
- **Field coverage & MockGCP alignment**: `create.yaml` / `update.yaml` coverage and real-vs-mock parity on the new field(s).
- **Omitted / Unset field contract**: defaults to unmanaged; flag only inaccurate unset claims (or note if explicit unset requires separate human design).
- **Upgrade backward compatibility**: `N/A (alpha-only)` or `COMPAT_UPGRADE_VERIFIED` marker details per reconciler (`tf`/`dcl`/`direct`, plus `direct` when TF/DCL dual-controller: `baseSha`, `headSha`, `phase2Start..phase2End`, `readCount`, `mutationCount`) + audit-log confirmation.
- **Freshness** and **scope**.
- The window and searches the capture used so a reviewer can repeat them.

End with `To make it good:` listing each required change, unless the grade is `good`.

## Keeping this skill current

Not during an assessment. Afterwards, by a separate PR: when a maintainer disagrees with a grade, update the rules here with the PR number.
