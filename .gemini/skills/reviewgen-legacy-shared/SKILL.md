---
name: reviewgen-legacy-shared
description: Shared review invariants and standards for all PRs touching legacy/brownfield KCC resources (dual-controller routing, real-GCP backwards compatibility, KCC explicit-spec contract, MockGCP alignment, and controller code template conventions).
---

# Shared Review Standards for Legacy Resources

This base skill contains the mandatory review invariants shared by all legacy/brownfield resource reviews (`reviewgen-legacy-feature` and `reviewgen-legacy-bugfix`). Read and apply this skill before applying the specialized feature or bug-fix criteria.

Note that the terms "legacy resource" and "brownfield resource" are used interchangeably throughout.

---

## 1. KCC Behavior Guideline: Explicit-Spec Contract

*   **No Silent Drift Ignoring**: Flag any controller branch or flag that silently ignores drift between `spec` and live GCP state (e.g., gating immutable-field validation behind an `acquisition` flag, or suppressing `location`/CMEK drift on out-of-band failover).
*   Ask for the specific use case justifying the exception:
    *   If no valid exception exists, require validating `desired` vs. `actual` unconditionally.
    *   If the behavior *is* intentional (e.g., out-of-band DR failover), require gating it behind an explicit opt-in annotation (matching `cnrm.cloud.google.com/sqlinstance-advanced-dr: "enabled"` in `pkg/controller/direct/sql/sqlinstance_advanced_dr.go`).

---

## 2. Controller Routing via `static_config.go`

Inspect `pkg/controller/resourceconfig/static_config.go` for the resource's `{Group, Kind}` entry under `ControllerConfigStatic`:

*   **Case 1: Unmigrated Dual-Controller Resource** (`DefaultController` is `Terraform` or `DCL`, and `SupportedControllers` includes `Direct`):
    *   Legacy target logs: compare **`_http_old_controller.log`** vs **`_http_old_controller_mock.log`**.
    *   Also check dual-controller traffic alignment (Section 5).
*   **Case 2: Unmigrated Single-Controller Resource** (only `Terraform` or `DCL` in `SupportedControllers`):
    *   Target logs: compare **`_http.log`** vs **`_http_mock.log`**.
*   **Case 3: Migrated Resource (Yellow Flag ⚠️)** (`DefaultController` is `Direct`):
    *   Adding or modifying behavior via a legacy TF/DCL patch does not make sense once the default controller has cut over to `Direct`.
    *   Flag this in the review summary and instruct the contributor to follow the Direct Controller workflow (`pkg/controller/direct/` and `apis/`).

---

## 3. Real GCP & MockGCP Verification

### A. Real GCP Test Execution (Mandatory First Step)
*   **New / Modified Fixture**: Confirm the real GCP test was actually executed for any new or changed fixture.
*   **Backwards Compatibility (Existing Fixtures)**: For any change to an existing resource, require running the **existing** test fixtures against real GCP (not just MockGCP or the new fixture) to prove existing use cases are not regressed.
*   **Detection Heuristics**:
    *   Look for expected minor/dynamic diffs between real logs and mock logs (e.g., server timestamps, IDs, volatile hashes).
    *   **Identical Logs Check**: If real and mock logs are 100% identical with no dynamic diffs, ask the contributor to confirm whether `hack/record-gcp` was actually run (rather than copying mock logs).
    *   Or confirm if the human contributor explicitly states in PR comments/description that they ran the real GCP test.
*   **Bot-Submitted PRs**: If submitted by a code bot (e.g., `lovelace-coder-bot`), explicitly ask the human reviewer to verify whether the bot ran the real GCP test (providing the time window).

### B. Mock Support & `realGCPSkipFixtures`
*   MockGCP support for the updated resource must work hermetically.
*   If a PR adds an existing fixture to `realGCPSkipFixtures` in `pkg/test/goldenalignment/golden_alignment_test.go`, evaluate the reason in context (it is not an automatic blocker). If it bypasses alignment for the changed resource instead of re-recording against real GCP, ask to remove the skip entry and re-record.

### C. HTTP Log Diffs & `golden_alignment_test.go`
*   Verify real vs. mock log diffs **do not contain discrepancies affecting the PR's target fields or behavior**.
*   If unexpected log diffs exist that `pkg/test/goldenalignment/golden_alignment_test.go` missed, updating `golden_alignment_test.go` is **out of scope** for the PR; instead, explicitly **recommend creating a follow-up GitHub issue** in the review summary to capture the test gap (do **not** run `gh issue create` automatically without user confirmation).

### D. KRM Golden Object Files (`_generated_object_<testname>.golden.yaml`)
*   For unmigrated dual-controller resources, inspect `_final_object_old_controller.golden.yaml` vs. `_generated_object_<testname>.golden.yaml` (and `_final_object.diff`) to verify status alignment.
*   **Skip Expected Migration Diffs**: Do **not** flag standard TF-vs-direct differences that are consistent across migrations (e.g., TF writing back `spec.resourceID` on `serverGeneratedIDField` resources causing `generation: 1 -> 2`).

---

## 4. Direct Controller Code Template & Conventions

*   **No ad-hoc mode flags on adapters**: Avoid introducing mode flags (like `acquisition bool`) that branch inside `Update()`; keep reconciliation symmetric across all reconciles.
*   **Standardized comparison helpers**: Prefer `common.CompareSpecifiedSpec` (`pkg/controller/direct/common/compare.go`) over adding ad-hoc output-only clearing or server-default clamping inside `populateDefaults`.
*   **Document API quirks explicitly**: When normalizing non-obvious GCP API behavior (e.g., GCP omitting default enum values like `ANY_API` so they decode as `*_UNSPECIFIED`), handle it explicitly with a brief comment explaining the API quirk.
*   **No Standalone Unit Tests in Controllers, Mappers, or MockGCP**: Do NOT create or require standalone `*_test.go` or `*_mappings_test.go` files inside `pkg/controller/direct/<service>/` or `mockgcp/mock<service>/`. Direct controllers and mappers are verified centrally via `TestFocusedMappers` in `pkg/fuzztesting/fuzztests` and the fixture test runner (`hack/record-gcp` and `hack/compare-mock`). When reporting a bug or reviewing PRs, verify behavior with E2E fixture tests (`create.yaml` / `update.yaml`) and mock alignment, never by asking for standalone unit tests. Only shared library packages outside controllers/mocks (e.g. general utilities under `pkg/util/` or `pkg/k8s/`) use targeted unit tests.

---

## 5. Dual-Controller Traffic Alignment

For an **unmigrated dual-controller resource**, inspect both:
*   Real logs: **`_http_old_controller.log`** vs. **`_http.log`** (`_http.diff`)
*   Mock logs: **`_http_old_controller_mock.log`** vs. **`_http_mock.log`** (`_http_mock.diff`)

Discrepancies in the target fields or behavior indicate the direct mapper/controller and legacy controller are out of sync.

---

## 6. Noise Filters

*   **Incremental ratcheting opt-ins**: Do **not** flag incremental opt-ins (such as enabling only a new test case in `tests/e2e/ratcheting.go` while leaving older fixtures unchanged) when the PR itself is an incremental improvement.
*   **Expected TF-vs-direct migration diffs**: Do **not** flag standard cross-migration differences such as TF writing back `spec.resourceID` on `serverGeneratedIDField` resources.
