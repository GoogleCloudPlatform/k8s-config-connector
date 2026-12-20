---
name: reviewgen-legacy-feature
description: Review guide and criteria for PRs adding or modifying features in legacy resources (TF patches, DCL patches, CRD changes, typed references, scenario tests, MockGCP alignment, and Direct Controller alignment).
---

# Review Guide for Legacy Resource Feature Changes

This skill outlines the review criteria for PRs that introduce new fields, update behaviors, or backport feature patches for **legacy resources** (Terraform-based, DCL-based, or unmigrated dual-controller resources).

> [!IMPORTANT]
> Read and apply [`reviewgen-legacy-shared`](../reviewgen-legacy-shared/SKILL.md) first for the shared invariants (`static_config.go` routing, real-GCP backwards compatibility, explicit-spec contract, MockGCP alignment, controller code template conventions, and noise filters).

---

## 1. API & Behavior Design

*   **Typed Resource References on `v1beta1`**: When a new `v1beta1` field references another GCP resource (e.g., a reservation ID string), check whether an existing reference type under `apis/.../*_reference.go` can be reused as a typed `*Ref` field instead of locking a raw string format into `v1beta1`.
*   **Opt-In Annotations for New Exceptions**: If the feature intentionally introduces behavior that departs from KCC's default contract (e.g., out-of-band DR failover drift suppression), verify it is gated behind an explicit opt-in annotation and documented.

---

## 2. Terraform (TF) Based Resource Changes

### Patch Verification
*   **Target Files**: `third_party/github.com/hashicorp/terraform-provider-google-beta/google-beta/services/[servicename]/resource_[servicename]_[typename].go` (or extracted schema files like `node_config.go`).
*   **Adding New Fields**:
    1. Verify schema addition in `map[string]*schema.Schema`.
    2. Verify expanding logic (Terraform struct -> GCP SDK).
    3. Verify flattening logic (GCP SDK -> Terraform struct).
*   **Modifying Existing Fields**:
    1. Schema definition updated as required.
    2. Related expanding/flattening logic updated to match.

### CRD & Service Mapping Changes
*   **Resource References**: Ensure new reference fields are configured in `config/servicemappings/[servicename].yaml` under `resourceReferences`.
*   **Template Expansion with Optional Fields**: When adding or modifying a `valueTemplate` (such as `resourceID.valueTemplate`), check whether any referenced field is optional with a schema default (e.g., `database` defaulting to `"(default)"`). `expandFieldTemplate` in `pkg/krmtotf/templating.go` only reads raw `r.Spec` / `r.Status` and does **not** apply TF schema defaults.
*   **CRD Schema Alignment**: Verify schema changes are reflected in the generated CRD under `config/crds/resources/`.

---

## 3. Declarative Resource Client Library (DCL) Based Resource Changes

> [!IMPORTANT]
> Triple check if DCL changes are strictly necessary before approving. Direct migrations are preferred.

*   **Target Files**: `third_party/github.com/GoogleCloudPlatform/declarative-resource-client-library/services/google/[servicename]/`.
*   **Multi-Version Requirement**: Changes **must** be made across all supported versions.
*   **Adding/Modifying Fields**: Verify `[typename].yaml`, expanding/flattening in `[typename]_internal.go`, supporting helpers, and generated CRD under `config/crds/resources/`.

---

## 4. Feature Test Coverage

*   **Fixture Coverage**: New fields and behavior changes must be covered in `create.yaml` and/or `update.yaml` under `pkg/test/resourcefixture/testdata/basic/`. Add multiple test cases when fields are mutually exclusive (`oneOf` or service-enforced).
*   **Scenario Tests for Multi-Step Lifecycles**: For stateful or out-of-band workflows (e.g., DR failover/switchover, abandon-and-reacquire), require a scenario test under `tests/e2e/testdata/scenarios/` (see `tests/e2e/testdata/scenarios/sqlinstance/advanced_dr_switchover` for reference).

---

## 5. Direct Controller Feature Alignment

*   **Direct Types, Mappers & Fuzzers**: If the legacy resource already has direct types (`apis/`), mappers (`pkg/controller/direct/`), and/or fuzzers, ensure the new/modified fields are added to all of them (plus any missing reference types).
*   **Direct Controller `Update()` Logic**:
    *   *Value equivalence diffing*: Handle formatting differences when desired and actual values are semantically equal.
    *   *Field comparison lists*: Add new fields to explicit comparison lists.
    *   *Immutability check removal*: When making a field mutable, remove obsolete immutability guards.
*   **Release Note for TF/DCL-Defaulted Resources**: If a dual-controller resource still defaults to Terraform or DCL in `static_config.go` and a PR only adds new fields to the direct controller, require a release-note warning that the new fields are silently ignored unless `alpha.cnrm.cloud.google.com/reconciler: direct` or a `ConfigConnectorContext` override is enabled.

---

## Standard Review Summary Template

```markdown
### Legacy Feature Review Results

* **KCC Behavior Guidelines**: [Pass/Fail] - (Explicit-spec contract respected or opt-in annotation used; typed `*Ref` used where applicable)
* **Real GCP Test Verification**: [Pass/Pending/Needs-Human-Verification] - (New fixture AND existing fixtures verified on real GCP for backwards compatibility)
* **TF / DCL Patch Integrity**: [Pass/Fail] - (Verified schema, expanders, flatteners, and `valueTemplate` optional-field defaults)
* **CRD & Service Mapping**: [Pass/Fail] - (CRD and servicemapping updated)
* **Test Fixture & Scenario Coverage**: [Pass/Fail] - (`create.yaml`/`update.yaml`, scenario tests for multi-step lifecycles; no standalone unit tests in controllers or mockgcp)
* **MockGCP and Real GCP Alignment**: [Pass/Fail] - (No unexpected diffs in new fields; checked any `realGCPSkipFixtures` additions in context)
* **Direct Controller Alignment**: [Pass/Fail] - (`apis/`, mappers, fuzzers, code template conventions, API-quirk comments, and release-note warning if TF/DCL-defaulted)

#### Actionable Findings:
1. [File/location, specific issue, concrete fix, and fixture test expectation]
```
