---
name: reviewgen-tf-field
description: Tailored review criteria for PRs adding new GCP API fields to existing Terraform- or DCL-default KCC resources (declarative semantics, upstream Terraform implementation comparison, TF/DCL patch correctness, CRD/Go types and backward compatibility, omitted/unset-field contract, E2E and MockGCP coverage, audit-probe evidence, and non-alpha upgrade backward-compatibility verification).
---

# Review Guide: Adding New Field(s) to a Terraform- or DCL-Default KCC Resource

Use this skill to review PRs produced by the legacy field addition workflow (`kcc-tf-field` / `update-terraform-fields` / `update-dcl-fields`). Unlike `reviewgen-brownfield-new-types` (which enforces strict zero-schema-change parity during TF/DCL-to-Direct migration), this guide checks **correctness, safety, and backward compatibility when adding new fields** to an existing Terraform- or DCL-default resource.

---

## 1. Controller Mode Gate (Mandatory First Check)

Inspect `pkg/controller/resourceconfig/static_config.go` for `{Group, Kind}`:
- **`DefaultController` MUST be `k8s.ReconcilerTypeTerraform` or `k8s.ReconcilerTypeDCL`.**
  - If `DefaultController` is `k8s.ReconcilerTypeDirect`: **FAIL / Request Changes**. Adding fields via TF/DCL patches on a Direct-default resource is wrong; direct the contributor to `.gemini/skills/add-missing-field/SKILL.md`.
- Check whether `SupportedControllers` ALSO includes `k8s.ReconcilerTypeDirect` (dual-controller resource). If yes, **Section 9 (Dual-Controller Alignment)** is mandatory.

---

## 2. Declarative Semantics and Side Effects Gate [judgment-required]

> [!IMPORTANT]
> Reviewers **must** read and apply [`kcc-review-declarative-semantics`](../kcc-review-declarative-semantics/SKILL.md) **before** proceeding to implementation-level review.
>
> Not every writable GCP API field should be exposed in KCC. Evaluate the original feature request, declarative semantics, same-resource and cross-resource side effects, and use-case compatibility. If the field represents an imperative operation, triggers non-idempotent actions, or introduces conflicting side effects, do NOT approve the implementation and flag for human design review.

---

## 3. Vendored Legacy Provider Patch Correctness (TF or DCL)

### 3A. Terraform Provider (TPG Beta) — when `DefaultController == ReconcilerTypeTerraform`

Inspect all modified files under `third_party/github.com/hashicorp/terraform-provider-google-beta/google-beta/services/<service>/`:

1. **Independent Upstream Terraform Comparison (Mandatory)**:
   - For PRs modifying the vendored Terraform provider, reviewers **must independently compare** the proposed implementation against the latest upstream [canonical HashiCorp Terraform Google Beta provider](https://github.com/hashicorp/terraform-provider-google-beta/tree/main/google-beta/services/) rather than relying solely on the PR author's implementation or PR description.
   - **Upstream Discovery**: Follow the discovery guidance in [`update-tf-provider-for-resource`](../update-tf-provider-for-resource/SKILL.md) Section 1 to locate and retrieve the canonical files from upstream (e.g. `google-beta/services/<service>/<filename>`).
   - **Detailed Comparison Scope**:
     - *Schema definitions and field attributes*: Field type (`TypeString`, `TypeBool`, `TypeInt`, `TypeList`, `TypeSet`, `TypeMap`), `MaxItems`, `Elem`, `Optional`, `Required`, `Computed`, `ForceNew`, `Default`, `ValidateFunc` (enums/formats), `ConflictsWith`, `ExactlyOneOf`.
     - *Expanders and flatteners*: How data is serialized into GCP API request payloads and deserialized from GCP GET responses into state (including `updateMask`, `ForceSendFields`, `NullFields`).
     - *Create, read, update, and delete (CRUD) logic*: Check `resource*Create`, `resource*Read`, `resource*Update`, and `resource*Delete`, including `d.HasChange(...)`, update masks, API call sequencing, and resource locking.
     - *Diff suppression, customization, and validation*: Crucially examine `DiffSuppressFunc` (e.g., suppressing diffs on server-modified or pre-registered resources such as `suppressDiffForPreRegisteredFleet`), `CustomizeDiff`, custom state migrators, and other nontrivial reconciliation logic. Do not stop at schema and CRUD mappings!
     - *Upstream acceptance tests*: Inspect relevant upstream test cases in `resource_*_test.go` and identify the lifecycle behaviors they exercise (e.g., pre-existing resources, out-of-band mutations, multi-step lifecycle transitions, interactions with other services/APIs).
   - *If upstream does not yet support the field*: Explicitly state this in the review (`N/A (not in upstream TPG)`) and evaluate the implementation directly against the underlying GCP API specification and behavior instead.
2. **Evaluating Behavioral Differences**:
   - Identify every material behavioral difference between the proposed implementation and upstream Terraform, and categorize whether it is:
     - *Intentional adaptation required by KCC's declarative semantics*: Differences necessitated by KCC's declarative lifecycle (e.g. continuous reconciliation vs Terraform CLI plan/apply).
     - *Necessary to preserve existing KCC-specific behavior or backward compatibility*: Preserving existing KCC patches (e.g., empty block flatteners returning `nil`, KCC-specific `ForceNew` overrides, custom reference handling).
     - *Upstream functionality outside requested scope*: Upstream features or fields not requested in the PR.
     - *Potential implementation omission or regression requiring investigation*: Missing diff suppression, missing update handling, or missing validation from upstream that could lead to infinite reconciliation loops, spurious mutations, or runtime errors.
   - *Invariants*: Do NOT blindly require upstream implementation parity when it conflicts with KCC's explicit-spec or omitted-field contracts. The underlying GCP API remains the source of truth for service behavior.
3. **Appropriate Regression Coverage for Upstream Behaviors**:
   - When material behavioral differences or nontrivial upstream behaviors are identified:
     - *Ordinary lifecycle*: Require standard fixture coverage (`create.yaml` + `update.yaml` under `pkg/test/resourcefixture/testdata/basic/<service>/<version>/<kind>/`).
     - *Multi-step workflows, pre-existing state, or resource migration*: Require dedicated scenario tests under `tests/e2e/testdata/scenarios/` (e.g., pre-registered resources, out-of-band updates, migrating from another KCC resource, or cross-resource interactions).
     - *Checked-in tests*: Prefer checked-in, reproducible regression tests over one-off manual verification.
     - *Empirical baseline verification*: Do not assume a behavioral difference exists solely because the code looks different. Request baseline verification against real GCP/MockGCP when necessary to establish actual impact.
     - *Scope limits*: Avoid expanding test coverage to unrelated GCP service edge cases that do not exercise KCC-specific behavior.
4. **Schema accuracy against GCP API**:
   - Field type (`TypeString`, `TypeBool`, `TypeInt`, `TypeList`, `TypeSet`, `TypeMap`), `MaxItems`, `Elem`, `Optional`/`Required`, `Computed`, `ForceNew`, `ValidateFunc` (enums), and `ConflictsWith`/`ExactlyOneOf` match the GCP REST API specification.
   - If the KCC Kind maps to multiple TF resources in `config/servicemappings/<service>.yaml` (for example both `google_compute_backend_service` and `google_compute_region_backend_service`), verify **every** mapped resource is updated consistently.
5. **Expander & Flattener symmetry**:
   - Expander maps the new TF schema field(s) into the GCP API create AND update request payloads (including `updateMask` / `ForceSendFields` / `NullFields` where the provider uses them).
   - Flattener reads the field(s) back from the GCP GET response into Terraform state.
   - Check that `Read`, `Create`, and `Update` functions all wire the new field(s) properly (not just `Create`!).
6. **Critical Backward-Compatibility Pitfalls (HIGH PRIORITY)**:
   - **Empty optional block flattening**: For any optional nested block (`TypeList`, `MaxItems: 1`), the flattener **MUST** return `nil` (or an empty slice) when the GCP response object is nil or all of its subfields are empty/unset. Returning `[]map[string]interface{}{{}}` causes Terraform to detect a phantom diff on existing resources (`0 blocks -> 1 block`), triggering unwanted `PATCH`/`PUT` calls or `ImmutableFieldsMutationError` if `ForceNew: true`!
   - **Unintended `Default:` values**: Flag any non-empty `Default:` on a newly added optional TF schema field unless GCP is guaranteed to return that exact default on every pre-existing resource. A mismatched `Default:` causes every existing KRM resource that omits the field to send an unexpected update on KCC upgrade.
   - **Preserved local KCC patches**: If the PR backports code from upstream TPG, verify it did not accidentally revert existing KCC-specific patches in the same file.

### 3B. Declarative Resource Client Library (DCL) — when `DefaultController == ReconcilerTypeDCL`

Inspect all modified files under `third_party/github.com/GoogleCloudPlatform/declarative-resource-client-library/` and `pkg/dcl/schema/embed/`:

1. **Multi-Version & Full 5-File Coverage**:
   - Verify the patch is applied consistently across **all** supported DCL API versions (`ga`, `beta/`, `alpha/`) for the resource (matching `pkg/dcl/metadata/metadata.go`).
   - Verify all five DCL components are updated for each version:
     1. OpenAPI schema `services/google/<service>/[beta|alpha/]<resource>.yaml` (`type`, `format`, `x-dcl-go-name`, `x-dcl-go-type`, `enum`, `readOnly`, `x-kubernetes-immutable`, `x-dcl-references`, `x-dcl-server-default`, `x-dcl-send-empty`),
     2. Go schema `services/google/<service>/[beta|alpha/]<resource>_schema.go` (`DCL<Resource>Schema()`),
     3. Go struct & `UnmarshalJSON` in `services/google/<service>/[beta|alpha/]<resource>.go`,
     4. `canonicalize*`, `canonicalizeNew*`, `compare*NewStyle` (with `OperationSelector` / `updateMask` wiring for mutable fields), `expand*`, and `flatten*` in `services/google/<service>/[beta|alpha/]<resource>_internal.go`,
     5. **Unstructured converters (`unstructured/google/<service>/[beta|alpha/]<resource>.go`)**: BOTH `<Resource>ToUnstructured` and `<Resource>FromUnstructured` map the new field (missing this silently drops the field at runtime!).
   - Verify `pkg/dcl/schema/embed/dcl_assets_vfsdata.go` was regenerated via `make generate-including-dcl`.
2. **Critical DCL Backward-Compatibility Pitfalls (HIGH PRIORITY)**:
   - **Empty nested struct handling**: `flatten*` MUST return `Empty<Nested>` / `nil` (not a non-empty zero-valued struct) when the GCP response object is absent/empty, and `canonicalize*` must treat `nil` and `Empty<Nested>` as equivalent so existing resources omitting the field do not trigger spurious updates.
   - **Server-defaulted fields**: New optional fields that GCP populates with a server default on existing resources MUST set `ServerDefault: true` in `compare*NewStyle` (`dcl.DiffInfo`) and `x-dcl-server-default: true` in `.yaml` so existing KRM objects omitting the field experience zero diff on upgrade.
   - **Resource references**: Reference fields MUST define `x-dcl-references` in `.yaml` so KCC generates `*Ref` fields and resolves references via `pkg/dcl/conversion`.

---

## 4. CRD, Go Types, Service Mappings / DCL Schemas & Docs Correctness

Determine whether the resource is **Case A** (`tf2crd`/`dcl2crd`-generated, no `apis/<service>/<version>/<kind>_types.go`) or **Case B** (has Go types in `apis/<service>/<version>/`):

1. **CRD Schema (`config/crds/resources/`)**:
   - Only the requested new field(s) (and their nested subfields / descriptions) are added.
   - **No breaking changes** to existing fields: no renames, removals, type changes, optional→required changes, enum narrowing, or unintended edits to shared structs (verify `TestCRDBackwardCompatibility` passes).
   - Output-only fields go under `status.observedState` (or `observedFields` in `config/servicemappings/<service>.yaml`), NOT `spec`.
   - User-settable fields go under `spec` and are **optional** (never newly `required` on an existing Kind).
2. **Go Types (Case B only — `apis/<service>/<version>/`)**:
   - Optional scalar primitives (`string`, `bool`, `int32`, `int64`, `float64`) **must be pointers** (`*string`, `*bool`, `*int64`).
   - Slices (`[]T`) and maps (`map[K]V`) **must NOT be pointers** (never `*[]string` or `*map[string]string`).
   - Proper kubebuilder annotations (`// +optional`, enums where appropriate), camelCase JSON tags with `,omitempty`, and regenerated `zz_generated.deepcopy.go` / `pkg/clients/generated/`.
   - Copyright year on new `.go`/`.sh` files is `2026`; copyright year on existing files is not modified.
3. **Resource References**:
   - If a new field references another GCP resource (e.g., KMS key, network, subnetwork, service account), it must use a KCC `*Ref` field AND be wired under `resourceReferences` in `config/servicemappings/<service>.yaml` (for TF, required for **both** Case A and Case B) or via `x-dcl-references` in `<resource>.yaml` + regenerated `pkg/dcl/schema/embed/dcl_assets_vfsdata.go` (for DCL).
4. **Acronyms & Resource Docs**:
   - Field names follow KCC acronym casing (`TestCRDsAcronyms` passes; exceptions in `tests/apichecks/testdata/exceptions/acronyms.txt` only when strictly required by TF snake_case mapping).
   - `scripts/generate-google3-docs/resource-reference/generated/` is regenerated (`make resource-docs`).
   - New fields are **not** silently added to `tests/apichecks/testdata/exceptions/missingfields.txt` without a compelling, documented justification.

---

## 5. Omitted / Unset Field Contract

Apply KCC's agreed contract for omitted or removed optional `spec` fields:
- **Default contract (unmanaged)**: If an optional field is omitted (or removed) from `spec`, the user does not care about it — KCC leaves it unmanaged and preserving the live GCP value is expected (**not** a bug or "silent no-op").
- **Explicit unset requires human design**: Not every field supports explicit unset/clearing semantics. If the PR or issue specifically requires explicit unset/clearing semantics, that must be handled separately by a human because it requires special design.
- **Review Action**:
  - Do **not** **Request Changes** or ask the author to modify the expander, `NullFields`, `ForceSendFields`, or `x-dcl-send-empty` merely because omitting the field preserves the live GCP value.
  - If the PR/issue specifically requires explicit unset semantics, escalate to a human for separate design rather than implementing ad-hoc clearing hacks in a standard field-addition PR.
  - If the PR description *does* make claims about unset behavior (e.g., in a `### Unset Behavior` section), verify those claims match the actual TF/DCL schema, expander, and GCP API behavior (including `ForceNew` / immutable errors on removal). Flag inaccurate claims.

---

## 6. E2E Test Coverage, Real-GCP Evidence & MockGCP Alignment

1. **New Field & Scenario Coverage**:
   - Dedicated or extended fixture under `pkg/test/resourcefixture/testdata/basic/<service>/<version>/<kind>/`:
     - **`create.yaml`** sets the newly added `spec` field(s).
     - **`update.yaml`** modifies the newly added mutable field(s) (required unless all new fields are `ForceNew`/immutable — verify against schema/API if omitted).
   - Output-only fields appear in `_generated_object_<testname>.golden.yaml`.
   - **Scenario Tests for Upstream Behavioral Differences & Multi-Step Lifecycles**:
     - When upstream comparison reveals custom diff suppression, multi-step workflows, pre-existing resource state (e.g., pre-registered resources), migration between resources, or cross-resource interactions, require a dedicated scenario test under `tests/e2e/testdata/scenarios/` (refer to `tests/e2e/testdata/scenarios/containercluster/fleet-preregistered-diff-suppression` and `tests/e2e/testdata/scenarios/sqlinstance/advanced_dr_switchover`).
     - Prefer checked-in, reproducible regression tests over one-off manual verification.
     - Do not assume a behavioral difference exists solely because code differs; request baseline verification against real GCP/MockGCP when necessary to establish actual impact.
     - Avoid expanding test coverage to unrelated GCP service edge cases that do not exercise KCC-specific behavior.
2. **Real-GCP Artifacts & Recording Hygiene**:
   - `_http.log`, `_http_mock.log`, `_http_report.md`, `_identities.yaml`, `_generated_object_<testname>.golden.yaml`, and `_audit_probe.log` (from `RECORD_AUDIT_PROBE=1 hack/record-gcp`) are committed for the added/updated fixture(s).
   - PR description documents the recording project and UTC start/end timestamps.
   - Confirm `_http.log` has no unexpected mutation failures (4xx/5xx on POST/PATCH/PUT/DELETE) or retry storms, and golden object ends `Ready=True` / `UpToDate`.
   - Confirm no code changes to `third_party/`, `config/servicemappings/`, `apis/`, or `config/crds/` happened *after* the last `_http.log` recording without re-recording.
3. **MockGCP Alignment & Scope Hygiene**:
   - Inspect `_http.log` vs `_http_mock.log` (or `_http_old_controller.log` vs `_http_old_controller_mock.log` for dual-controller kinds): there must be **zero discrepancies in the newly added field(s)**!
   - **Flag test-framework hacks**: Do NOT allow editing `pkg/test/resourcefixture/golden_alignment_test.go` to mask diffs in the new field, nor unscoped global normalizers in `mockgcp/mock<service>/normalize.go` (every `Previsit` normalizer must be scoped to its service domain).
   - Confirm the target Kind was removed from `ShouldTestRereconiliation` exclusions in `tests/e2e/ratcheting.go` (unless there is a documented pre-existing blocker).
   - Confirm no stray files (`heap.prof`, `*.diff` for unrelated fixtures, edits to `SKILL.md` inside feature PRs).

---

## 7. Backward-Compatibility Verification (Non-Alpha CRDs Only)

Inspect `spec.versions[].name` in the Kind's CRD under `config/crds/resources/`:
- If **alpha-only** (`v1alpha1` only): backward-compatibility upgrade test is not required (note `N/A (alpha-only)`).
- If **non-alpha** (`v1beta1` or `v1`):
  - If this PR is currently on `step/tf-field-implement` (before `step/tf-field-compat` has run in the grouped PR), verify static backward-compat hygiene (Section 3.3 empty-block flattener & no mismatched `Default:`, plus `TestCRDBackwardCompatibility`) and note that `step/tf-field-compat` will run the live upgrade test next.
  - Once `step/tf-field-compat` has run (or on a standalone PR): verify the backward-compatibility upgrade test (`hack/tf-compat-test/run.sh`) ran against an existing resource (old CRD + old controller -> kill -> new CRD + new controller) and confirmed:
    1. New controller executed a `GET` read against GCP,
    2. Resource stayed `Ready=True` (`UpToDate`),
    3. **Zero** `Update`/`Patch`/`Put`/`Post`/`Delete` API requests were sent!
    (For dual-controller non-alpha kinds, `step/tf-field-direct` additionally verifies the Direct opt-in path with `--reconciler direct`.)

---

## 8. Critical Data / Infrastructure Extra Scrutiny

If the Kind manages critical data, stateful storage, core networking, compute clusters, or IAM/security (or carries `tf-field/critical-infra`), explicitly double-check and call out in the review summary:
- Any `ForceNew: true` attribute that could reject updates or cause diff failures on existing clusters.
- Any `Default:` or flattener edge case that could trigger an unexpected API mutation on upgrade.
- Whether the issue/PR specifically requests explicit unset semantics (escalate to a human for separate design) or makes inaccurate claims about omitted/unset behavior.

---

## 9. Dual-Controller Alignment (When `Direct` Is Also in `SupportedControllers`)

If `static_config.go` lists `ReconcilerTypeTerraform` or `ReconcilerTypeDCL` as default and `ReconcilerTypeDirect` as supported:
- Verify `apis/`, direct mappers (`pkg/controller/direct/<service>/`), fuzzer (`_fuzzer.go`), and direct controller `Update()` diffing/field-comparison logic are updated for the new field(s).
- Verify traffic parity between legacy (`_http_old_controller.log` / `_http_old_controller_mock.log`) and direct (`_http.log` / `_http_mock.log`) logs for the new field(s).
- In `kcc-tf-field`, `step/tf-field-direct` (`verify-direct`) runs a dedicated review with `.gemini/skills/reviewgen-direct-new-field/SKILL.md`, checks `TestFocusedMappers`, and (for non-alpha CRDs) verifies upgrade backward compatibility on the Direct path (`hack/tf-compat-test/run.sh --reconciler direct --target real`).

---

## 10. Release Note

Verify the PR description includes a `release-note` block matching:
````markdown
```release-note
<ResourceKind>: Added support for <field_path>.
```
````

---

## Standard Review Summary Template

```markdown
### TF Field Addition Review Results

* **Controller Mode (`static_config.go`)**: [Pass/Fail] - (`DefaultController: Terraform|DCL`; dual-controller: [Yes/No])
* **Declarative Semantics & Side Effects**: [Pass / Flagged for Human Design / Uncertain]
* **Upstream Terraform Alignment**: [Pass / Needs Investigation / N/A]
  - Upstream implementation reference:
  - Material behavioral differences:
  - KCC-specific justification:
  - Regression test coverage:
* **TF/DCL Patch & Backward-Compat Safety**: [Pass/Fail] - (Schema, expanders, flatteners, empty-block/struct handling, no mismatched `Default:`, DCL `unstructured` & multi-version coverage)
* **CRD / Go Types / Service Mapping / Docs**: [Pass/Fail] - (No breaking CRD changes, pointers/refs/acronyms/resource-docs verified)
* **Omitted / Unset Field Contract**: [Pass / Needs Human Design / Fail] - (Defaults to unmanaged; no inaccurate unset claims or unrequested clearing hacks)
* **Test Coverage & Real/Mock Alignment**: [Pass/Fail] - (`create.yaml` / `update.yaml`, scenario tests where applicable, `_audit_probe.log`, `_http.log` vs `_http_mock.log`, ratcheting)
* **Upgrade Backward Compatibility (Non-Alpha)**: [Pass / Pending `step/tf-field-compat` / Fail / N/A (alpha-only)] - (Zero Update/Patch on old→new controller upgrade)
* **Dual-Controller Alignment**: [Pass / Fail / N/A]
* **Release Note**: [Pass/Fail]

#### Actionable Findings:
1. [File and line number, specific issue, and required fix]
```
