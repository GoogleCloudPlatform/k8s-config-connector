---
name: reviewgen-legacy-bugfix
description: Review guide and criteria for PRs fixing bugs in legacy/brownfield KCC resources (root-cause verification, minimal scope, regression testing, shared-package blast radius, and dual-controller parity).
---

# Review Guide for Legacy Resource Bug-Fix Changes

This skill outlines the review criteria for PRs that fix bugs in **legacy resources** (Terraform-based, DCL-based, or unmigrated dual-controller resources).

> [!IMPORTANT]
> Read and apply [`reviewgen-legacy-shared`](../reviewgen-legacy-shared/SKILL.md) first for the shared invariants (`static_config.go` routing, real-GCP backwards compatibility, explicit-spec contract, MockGCP alignment, controller code template conventions, and noise filters).

---

## 1. Root Cause & Scope

*   **Root-Cause Alignment**: Verify the change fixes the actual root cause (e.g., TF expander/flattener, `krmtotf` overlay, direct comparator, or MockGCP bug) rather than masking symptoms.
*   **Minimal Scope**: Ensure the PR does not bundle unrelated refactors, schema changes, or behavior changes that belong in a separate PR.
*   **Shared-Package Blast Radius**: When a bug fix adds a resource-specific special case in a shared package (e.g., `if r.Kind == "..."` in `pkg/krmtotf/managedfields.go`), verify:
    *   Why the fix cannot be applied generically.
    *   Whether other CRDs are affected by the same underlying bug or could be regressed by a generic fix.

---

## 2. Regression Testing

*   **Fails Before, Passes After**: Require a regression test (unit test and/or E2E fixture) that reproduces the exact bug and proves the fix resolves it.
*   **Upstream Backport Verification**: When backporting a fix into `third_party/` (e.g., from `GoogleCloudPlatform/magic-modules`), verify the patch matches upstream behavior and does not drop local KCC-specific patches.

---

## 3. Dual-Controller Parity

*   When fixing a bug on an unmigrated dual-controller resource (`Terraform`/`DCL` + `Direct`), check whether the **other** controller suffers from the same bug:
    *   If both controllers are affected, verify the fix addresses both (or note clearly why only one controller needs a change).
    *   Check MockGCP as well: if MockGCP hid or diverged from the real GCP behavior, verify the mock fix matches real GCP recordings.

---

## Standard Review Summary Template

```markdown
### Legacy Bug-Fix Review Results

* **Root Cause & Scope**: [Pass/Fail] - (Fixes actual root cause; minimal scope; shared-package special cases justified)
* **KCC Behavior Guidelines**: [Pass/Fail] - (Explicit-spec contract respected)
* **Real GCP Test Verification**: [Pass/Pending/Needs-Human-Verification] - (Regression fixture AND existing fixtures verified on real GCP for backwards compatibility)
* **Regression Test Coverage**: [Pass/Fail] - (Unit/E2E test reproduces the bug and verifies the fix)
* **MockGCP and Real GCP Alignment**: [Pass/Fail] - (Mock matches real GCP; checked any `realGCPSkipFixtures` additions in context)
* **Dual-Controller Parity**: [Pass/Fail/N/A] - (Checked whether the other controller is affected; code template conventions followed)

#### Actionable Findings:
1. [File/location, specific issue, concrete fix, and unit vs. E2E test expectation]
```
