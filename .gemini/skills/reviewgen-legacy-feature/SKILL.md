---
name: reviewgen-legacy-feature
description: Review guide and criteria for PRs adding or modifying features in legacy resources (upstream Terraform implementation comparison, TF patches, DCL patches, CRD changes, typed references, scenario tests, MockGCP alignment, and Direct Controller alignment).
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

### Upstream Comparison & Patch Verification
*   **Target Files**: `third_party/github.com/hashicorp/terraform-provider-google-beta/google-beta/services/[servicename]/resource_[servicename]_[typename].go` (or extracted schema files like `node_config.go`).
*   **Independent Upstream Terraform Comparison (Mandatory)**:
    - For PRs modifying the vendored Terraform provider, reviewers **must independently compare** the proposed implementation against the latest upstream [canonical HashiCorp Terraform Google Beta provider](https://github.com/hashicorp/terraform-provider-google-beta/tree/main/google-beta/services/) rather than relying solely on the PR author's implementation or description.
    - Follow discovery guidance in [`update-tf-provider-for-resource`](../update-tf-provider-for-resource/SKILL.md) Section 1 for locating upstream files.
    - Compare:
      1. **Schema definitions and field attributes**: `Type`, `Optional`, `Required`, `Computed`, `ForceNew`, `Default`, `ValidateFunc` (enums/formats), `ConflictsWith`, `ExactlyOneOf`.
      2. **Expanders and flatteners**: payload generation and response parsing symmetry (including `updateMask`, `ForceSendFields`, `NullFields`).
      3. **Create, read, update, and delete (CRUD) logic**: `resource*Create`, `resource*Read`, `resource*Update`, `resource*Delete`, `d.HasChange(...)`, update masks, API sequencing, and locking.
      4. **Nontrivial provider behavior**: Crucially examine `DiffSuppressFunc` (e.g. diff suppressors for pre-registered or server-managed state like `suppressDiffForPreRegisteredFleet`), `CustomizeDiff`, custom state migrators, and other custom reconciliation or validation logic. Do not stop at schema and CRUD mappings!
      5. **Upstream acceptance tests**: Review relevant upstream tests (`resource_*_test.go`) and the lifecycle behaviors they exercise (e.g., pre-existing resources, out-of-band updates, multi-step transitions, cross-service interactions).
    - If upstream Terraform does not yet support the field, explicitly state that in the review (`N/A (not in upstream TPG)`) and evaluate the implementation directly against the underlying GCP API instead.
*   **Evaluating Behavioral Differences**:
    - Identify material behavioral differences and determine whether they are:
      - *Intentional adaptations required by KCC's declarative semantics*.
      - *Necessary to preserve existing KCC-specific behavior or backward compatibility* (e.g., empty block flatteners returning `nil`, KCC-specific `ForceNew` overrides, custom reference handling).
      - *Upstream functionality outside the requested scope*.
      - *Potential implementation omissions or regressions requiring further investigation* (e.g., omitted diff suppression causing infinite reconciliation loops, missing update handlers, missing validation).
    - *Invariants*: Do not blindly require upstream implementation parity when it conflicts with KCC's explicit-spec or omitted-field contracts. The underlying GCP API remains the source of truth for service behavior.
*   **Appropriate Regression Coverage**:
    - When material behavioral differences or nontrivial upstream behaviors are identified, evaluate whether existing tests exercise those differences:
      - Standard fixture coverage (`create.yaml` / `update.yaml`) for ordinary resource lifecycle behavior.
      - Dedicated scenario tests under `tests/e2e/testdata/scenarios/` for multi-step workflows, pre-existing resource state, migration, or interactions with other KCC resources.
      - Prefer checked-in, reproducible regression tests over one-off manual verification.
      - Do not assume a behavioral difference exists solely because the implementation differs; request baseline verification when necessary to establish the actual impact.
      - Avoid expanding test coverage to unrelated GCP service edge cases that do not exercise KCC-specific behavior.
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
*   **Scenario Tests for Multi-Step Lifecycles & Upstream Behavioral Differences**:
    - For stateful or out-of-band workflows, pre-registered resources, resource migration, or material behavioral differences identified during upstream comparison (e.g., DR failover/switchover, abandon-and-reacquire, pre-registered clusters, migrating from another resource), require a scenario test under `tests/e2e/testdata/scenarios/` (refer to `tests/e2e/testdata/scenarios/containercluster/fleet-preregistered-diff-suppression` and `tests/e2e/testdata/scenarios/sqlinstance/advanced_dr_switchover`).
    - Prefer checked-in, reproducible regression tests over one-off manual verification.
    - Do not assume a behavioral difference exists solely because the implementation differs; request baseline verification when necessary to establish the actual impact.
    - Avoid expanding test coverage to unrelated GCP service edge cases that do not exercise KCC-specific behavior.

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
* **Upstream Terraform Alignment**: [Pass / Needs Investigation / N/A]
  - Upstream implementation reference:
  - Material behavioral differences:
  - KCC-specific justification:
  - Regression test coverage:
* **TF / DCL Patch Integrity**: [Pass/Fail] - (Verified schema, expanders, flatteners, diff suppressors / CustomizeDiff, and `valueTemplate` optional-field defaults)
* **CRD & Service Mapping**: [Pass/Fail] - (CRD and servicemapping updated)
* **Test Fixture & Scenario Coverage**: [Pass/Fail] - (`create.yaml`/`update.yaml`, scenario tests for multi-step lifecycles and upstream behavioral differences; no standalone unit tests in controllers or mockgcp)
* **MockGCP and Real GCP Alignment**: [Pass/Fail] - (No unexpected diffs in new fields; checked any `realGCPSkipFixtures` additions in context)
* **Direct Controller Alignment**: [Pass/Fail] - (`apis/`, mappers, fuzzers, code template conventions, API-quirk comments, and release-note warning if TF/DCL-defaulted)

#### Actionable Findings:
1. [File/location, specific issue, concrete fix, and fixture test expectation]
```
