---
name: reviewgen-direct-new-field
description: Comprehensive review guide for PRs adding new fields (or modifying field mappings/behavior) in Direct controllers, covering declarative semantics, Direct-defaulted resources, and Direct-only additions on TF/DCL-defaulted dual-controller resources.
---

# Review Guide for Direct Controller New Field PRs

Use this review guide when reviewing PRs that add new fields (or modify field behavior) in Direct controllers (`apis/` and `pkg/controller/direct/`) **without** modifying `third_party/` Terraform/DCL patches (use `reviewgen-legacy-feature` if `third_party/` TF/DCL files change).

This skill covers both:
1. **Direct-defaulted resources** (`DefaultController: Direct` in `pkg/controller/resourceconfig/static_config.go`).
2. **Direct-only additions on TF/DCL-defaulted dual-controller resources** (`DefaultController: Terraform` or `DCL`, with `Direct` in `SupportedControllers`).

## Execution Order & Rule Graduation Tags

Run the review in strict order:
1. **Mandatory Pre-Implementation Checks**: Evaluate the **Declarative Semantics and Side Effects Gate** and **Breaking Changes Policy** *before* reviewing implementation code. If the field represents an imperative operation, introduces conflicting side effects, or breaks non-alpha compatibility, halt or flag for human review before proceeding.
2. **Implementation & Test Review**: Proceed through Phase 1 (Proto/SDK, API Types & Controller) and Phase 2 (E2E Fixtures & Backward Compatibility).
3. **Final Synthesis**: Complete Phase 3 (Release Note and Cleanliness), ensuring the **Release Note check happens last**, after you have the full picture across schema, `static_config.go`, controller logic, and test results.

Each rule carries a graduation tag for the retro / guardrail improvement loop:
- **`[deterministic-candidate]`**: Temporary manual review check targeted to graduate into `dev/linters/`, `dev/ci/presubmits/`, or shared test suites. Once enforced deterministically, prune or simplify the rule here.
- **`[judgment-required]`**: Permanent semantic/contextual review criterion.

---

## Top-Level Policy: Breaking Changes (`v1alpha1`-Only vs. `v1beta1`)

Before reviewing individual files, identify any **breaking changes** (schema or behavioral):
- **Schema breaking changes**: removing/renaming fields, incompatible type changes (including changing `*string` -> `*Ref` or mutating a shared nested struct in `types.generated.go`), adding new required fields (`// +required`), or tightening validation (e.g., adding new enum restrictions on an existing field).
- **Behavioral breaking changes**: altering existing test fixtures' `POST` (Create) or `PATCH`/`PUT` (Update / Re-reconcile) payloads when the new field is unset (unless explicitly justified).

Apply this rule uniformly across all phases:
- **`v1alpha1`-only Kinds** (CRDs whose `spec.versions` contain only `alpha` versions, with no `v1beta1` schema): breaking changes—including shared-struct changes in `types.generated.go` that affect only `v1alpha1`-only Kinds—**are allowed** *(note: `TestCRDBackwardCompatibility` in CI still checks already-released `v1alpha1` CRDs not in `BLOCKED_KINDS`)*.
- **Kinds containing a `v1beta1` schema** (including any shared struct in `types.generated.go` referenced by a Kind with `v1beta1`): breaking changes are **not allowed**. Flag any breaking schema or behavioral change and let the contributor/authoring agent choose a backward-compatible alternative.

---

## Declarative Semantics and Side Effects Gate [judgment-required]

Not every writable GCP API field should be directly exposed through a KCC resource's `spec`. Some fields represent imperative operations, trigger non-idempotent actions, or introduce side effects that cause drift in the same or other KCC-managed resources. A technically correct implementation with passing E2E tests does not necessarily imply a correct API design.

Reviewers **must** evaluate this gate **before** proceeding to implementation-level review.

### 1. Context & User Intent Discovery
- Reviewers **must first read the original feature request**, including the parent tracking issue and all relevant discussions, to understand the user's intended use case and workflow.
- Evaluate both the underlying GCP API semantics and the compatibility of the intended workflow with KCC's declarative resource model.
- Verify behaviors against authoritative GCP API documentation, API definitions, and real-GCP evidence where necessary, rather than assuming that the proposed design is correct.

### 2. Core Evaluation Criteria

| Check | Review question |
|---|---|
| **Declarative semantics** | Does the field represent desired state that can be repeatedly reconciled without unintentionally triggering additional operations? |
| **Same-resource side effects** | Does configuring this field implicitly modify other fields on the same resource, causing reconciliation conflicts, persistent drift, or unintended mutations of unspecified fields? |
| **Cross-resource side effects** | Does configuring this field implicitly create, modify, or delete other resources in a way that conflicts with their independent declarative management? |
| **Use-case compatibility** | Does the intended use case (e.g., disaster recovery) involve imperative operations or external state transitions that cause subsequent KCC reconciliation to undo the intended operation, create reconciliation conflicts, or prevent convergence? |

### 3. Review Outcome & Action Guidance

- **Declarative and compatible**:
  - The field represents idempotent desired state without conflicting side effects. Proceed with the existing implementation review.
- **Non-declarative or conflicting side effects**:
  - **Do NOT approve the implementation.** Flag the issue for human design review before approving.
  - Explain the concrete scenario, affected fields or resources, and why ordinary reconciliation cannot safely support it.
  - *Note*: Do not assume that a non-declarative field must be rejected outright. It may require an alternative API design, explicit ownership semantics, or a separate operation mechanism (e.g., a dedicated action CRD or operation controller).
- **Uncertain**:
  - **If the intended use case is unclear**: Request clarification from the issue author before proceeding.
  - **If GCP API documentation does not establish whether an operation modifies KCC-managed fields or resources**: Require a real-GCP verification test to:
    1. Perform the operation described in the intended use case against real GCP.
    2. Compare the affected resources before and after the operation (inspecting GET payloads and Cloud Audit Logs).
    3. Verify whether subsequent KCC reconciliation undoes the intended operation, creates reconciliation conflicts, or prevents convergence.
  - **Do NOT approve** the field addition until declarative compatibility is established.

### 4. Concrete Reference Examples

- **Declarative Field Addition (Pass)** — *e.g., PR #18530 (`instanceLifecyclePolicy` on `ComputeInstanceGroupManager`)*:
  - *Use Case*: User configures `defaultActionOnFailure: DO_NOTHING` to turn off automatic repair on a Managed Instance Group so that a `ComputeInstanceGroupManagerResizeRequest` can be created.
  - *Evaluation*: Represents persistent desired configuration/policy on the MIG. Repeated reconciliation is idempotent and does not mutate other fields or undo external state.
- **Imperative / Action Field (Flag for Human Review)** — *e.g., one-time action triggers*:
  - *Scenario*: A field representing a one-time operation, such as triggering a manual backup/snapshot, rebooting an instance, executing a maintenance task, or resetting credentials (e.g., `triggerRestart: true`, `reset: true`).
  - *Evaluation*: Not declarative. Continuous reconciliation would repeatedly re-trigger the action on every sync loop, or require ambiguous state-clearing logic.
- **Conflicting External State Transitions (Flag for Human Review)** — *e.g., Disaster Recovery / Failover*:
  - *Scenario*: A field controlling primary/replica roles or failover state in a database cluster (e.g., promoting a read replica to primary during disaster recovery).
  - *Evaluation*: If an external automated DR workflow or operator promotes the replica during an outage, subsequent KCC reconciliation of the manifest (which still declares the replica role) would attempt to demote the resource back, undoing the failover or causing endless reconciliation conflicts. Requires architectural design (e.g., failover annotations or separate lifecycle management).

---

## Phase 1: Proto/SDK, API Types & Direct Controller

### 1A. Proto & Client-Library Additions (If New Field Is Not in Existing Proto/SDK)

*   **Go Client Library Updates (`go.mod` & `mockgcp/go.mod`)** `[partially deterministic-candidate]`:
    *   If `cloud.google.com/go/<service>` is updated, verify **both** root `go.mod` and `mockgcp/go.mod` use matching versions.
    *   Inspect `git diff go.mod mockgcp/go.mod`: only the target service library (and strictly required transitive dependencies) may change. Reject collateral version bumps to unrelated libraries and strictly forbid `replace` directives.
    *   Verify any unrelated new proto fields exposed by the SDK bump are marked `f.Unimplemented_NotYetTriaged(...)` in `pkg/controller/direct/<service>/*_fuzzer*.go` so `go test ./pkg/fuzztesting/fuzztests/...` and `fuzz-roundtrippers` pass.
*   **Proto Source Additions / Overrides (`apis/git.versions`, `--proto-source-path`, `mockgcp/apis/`, `generate-proto.sh`)** `[judgment-required]`:
    *   If the new field was not in the pinned `apis/git.versions` proto, verify added/overridden proto definitions (in `mockgcp/apis/...`, pinned via `--proto-source-path` in `apis/<service>/generate.sh`, or updated in `apis/git.versions`) match the official GCP API/proto (exact field names, field numbers, proto types, `google.api.field_behavior`, and `google.api.resource_reference`).
    *   If overriding an existing upstream proto via `mockgcp/apis/...`, verify `dev/tools/controllerbuilder/generate-proto.sh` copies it before compiling and `kccProtoOverrides` in `dev/tools/controllerbuilder/pkg/sourcelinks/sourcelinks.go` is updated if needed.
    *   Verify proto/SHA changes do not cause unintended collateral diffs across unrelated services (`make generate` / `validate-generated-files` clean).

### 1B. API, Go Types (`*_types.go`) & CRD Schema

*   **Pointer Types & Collections** `[deterministic-candidate]`:
    *   **All** Go scalar primitive fields (`string`, `bool`, `int32`, `int64`, `float64`)—**including required fields**—**must** be pointers (`*string`, `*bool`, `*int32`, `*int64`, `*float64`), because required fields can become optional over time and pointers distinguish unset (`nil`) from zero values. Annotate required fields with `// +required` rather than using non-pointer types. *(The only canonical exception is `Location string` inside an embedded `*parent.ProjectAndLocationRef`.)*
    *   Slice (`[]T`) and map (`map[K]V`) fields must **not** be pointers (never `*[]string` or `*map[string]string`).
*   **Typed Resource References (`*Ref`)** `[partially deterministic-candidate]`:
    *   Any `Spec` field representing a GCP resource identifier, name, or URI (e.g., projects, networks, subnetworks, KMS keys, service accounts, network attachments, sibling resources) must use a typed `<TargetKind>Ref` struct (not `*string` / `[]string`), with `// +kcc:proto:field=...` where needed.
    *   **Strictly reject** deleting, truncating, or altering proto doc comments on `*string`/`[]string` fields to evade `TestMissingRefs`.
    *   New `<TargetKind>Ref` types must live in `apis/<target_service>/<version>/<targetkind>_reference*.go` (with matching `_identity*.go`), **never** inline in `*_types.go` and **never** under deprecated `apis/refs/v1beta1/`. Must delegate `Normalize` to `refs.Normalize` (or `ValidateExternal` if external-only), and `SetExternal` must clear `Name` and `Namespace`.
*   **Schema Compatibility, Nested Snapshots & Copyright** `[deterministic-candidate]`:
    *   Verify `TestCRDBackwardCompatibility` / `crd-mcp-server` / `diff-crds` passes against the base branch in accordance with the Top-Level Breaking Change Policy.
    *   Never reuse another resource's top-level `<Kind>Spec` struct for a nested snapshot field (which leaks `projectRef`, `location`, `resourceID` into the nested CRD schema).
    *   Every hand-written nested struct in `*_types.go` must carry `// +kcc:proto=<full.proto.MessageName>` and include `<Struct>` in its Go struct name (`TestHandWrittenProtoStructAnnotationsAndNaming`).
    *   New `.go` and `.sh` files must carry the Apache 2.0 copyright header with the **current calendar year**; copyright years on existing files must not be modified.
*   **Manual Changes in `*_types.go`, Acronym Nuances & Enum Validation** `[judgment-required]`:
    *   Manual definitions/edits in `*_types.go` are justified when:
        1. The field is a **top-level field** directly under `Spec` or `ObservedState`.
        2. A **nested field under `Spec`** is a reference or contains a reference (`*Ref`).
        3. A **missing acronym mapping** in `controllerbuilder` requires manually fixing the Go field name and especially the `json` tag name.
    *   **Missing acronym nuance**: Prefer adding a new acronym to `controllerbuilder` when it appears for the first time to prevent future violations; however, if adding it globally would trigger backward-compatibility failures across existing CRDs, fix it manually in `*_types.go` for the target resource and handle the global change separately.
    *   **Pure generated nested structs in `*_types.go`** (placed manually instead of remaining in `types.generated.go`): flag under the Contributor Cleanliness Policy in Phase 3.
    *   **`+kubebuilder:validation:Enum`**: Not encouraged by default (reviewers should not ask for it). Only accept it in `*_types.go` when intentionally added to solve an identified functional problem, and check whether omitting `*_UNSPECIFIED` prevents users from resetting the field back to unspecified once set.
*   **Generated Files Sync** `[deterministic-candidate]`:
    *   Verify `types.generated.go`, `mapper.generated.go` (or `<kind_lower>_mapper.go`), `zz_generated.deepcopy.go`, and CRD YAML under `config/crds/resources/` are updated and in sync (`generate.sh` / `validate-generated-files`), with no out-of-scope edits to `dev/tools/controllerbuilder/` or `missingrefs.txt`.
*   **Boolean Fields Deep Check (Trigger: any newly added `boolean` CRD field)** `[deterministic-candidate for framework suite]`:
    *   **Mapping nullability**: Check whether the target proto field is **nullable** (`*bool` / `optional bool`: `(false, true, nil)` -> `(false, true, nil)`) or **non-nullable** (`bool`: `(false, true, nil)` -> `(false, true, false)`). In `ObservedState`, check whether `direct.LazyPtr` collapses `false` -> `nil`.
    *   **4 lifecycle cases**:
        1. **Create with `false`**: Creating a resource with the boolean set to `false` must preserve/send `false`, not drop it.
        2. **Update `true` -> `false`**: Updating an existing resource from `true` to `false` must detect the change and send `false`.
        3. **Unset (`nil`) when GCP has `true`**: Not specifying the field in KRM must keep GCP's `true` (adopt/no-op update; must not overwrite to `false`).
        4. **Unset (`nil`) when GCP has `false`**: Not specifying the field in KRM must keep GCP's `false` (no-op update).
    *   **KCC unset semantics & re-reconciliation**: Not specifying a field (`nil`) means keep whatever value is in GCP; explicit sentinel values (e.g., `*_UNSPECIFIED`) pass as-is to the API; verify proto-value changes trigger updates while identical proto values (`nil` vs `false` on non-nullable `bool`) are no-ops.

### 1C. Mappers, Fuzzers & Direct Controller Logic

*   **Mapper Completeness, Placement & Fuzzer Coverage** `[partially deterministic-candidate]`:
    *   Verify `ToProto` and `FromProto` map new fields symmetrically for round-tripping. Check `mapper.generated.go` for `// MISSING:` comments (e.g., on renamed reference fields); custom mappers must be implemented in `mapper.go`, `<kind_lower>_mapper.go`, or existing `*_mappings.go` files, matching `TestDirectResourceFileNaming` for new files.
    *   **No manual maintenance of logically equivalent generated mappers (best effort)**: If a manual `*_FromProto` / `*_ToProto` function in `mapper.go`, `<kind_lower>_mapper.go`, or `*_mappings.go` is **both generatable and logically equivalent** to what `controllerbuilder generate-mapper` emits in `mapper.generated.go`, do not maintain it manually—let `mapper.generated.go` own it *(review at best effort and enforce under the Contributor Cleanliness Policy in Phase 3)*. Only functions with intentional behavioral differences or non-generatable mappings belong in manual mapper files.
    *   Verify `pkg/controller/direct/<service>/*_fuzzer*.go` registers new fields (`f.SpecField` / `f.StatusField`), removes them from `Unimplemented*`, and passes `FOCUS=<Kind> go test ./pkg/fuzztesting/fuzztests -run TestFocusedMappers` and `dev/ci/presubmits/fuzz-roundtrippers`.
*   **Mapper `if`-Guard Purity (`*_mappings.go`)** `[judgment-required]`:
    *   Mappers should generally perform pure 1:1 structural translation, not inject conditional business logic.
    *   Distinguish **justified guards** (faithful/backward-compatible translation, preventing disabled GCP defaults from polluting `status.observedState`, `oneOf`, or nil/format guards) from **unnecessary/suspicious guards** (redundant `if` checks duplicating `in == nil` inside `*_FromProto` or leaking controller validation/defaulting into mappers). Flag unnecessary guards under the Contributor Cleanliness Policy in Phase 3 (unless causing wrong translation/data loss, which is always blocking).
*   **`mapCtx.Err()` Check** `[deterministic-candidate]`:
    *   Verify **every** `*_FromProto(mapCtx, ...)` and `*_ToProto(mapCtx, ...)` call in `*_controller.go` immediately checks `if mapCtx.Err() != nil { return ... }` before issuing any GCP RPC (`Create` / `Update`) or updating KRM status, so mapper errors do not silently send zero/partial payloads.
*   **Direct Controller Core Invariants** `[judgment-required]`:
    *   **Do NOT flip `DefaultController` in `static_config.go`**: A new-field PR must not switch a TF/DCL-defaulted resource's `DefaultController` to `Direct` (or add `cnrm.cloud.google.com/default-controller=direct`).
    *   **Client & Adapter structure**: Prefer GAPIC REST client (`New<Service>RESTClient`) where supported; store desired KRM (`*krm.<Kind>`) on `Adapter`; resolve/normalize references in `AdapterForObject` / `Create` / `Update` before proto mapping (`DeepCopy()` before ref resolution is only needed if two steps in the same reconcile need pre- and post-normalization specs).
    *   **Diffing & UpdateMask**: Prefer `common.CompareBrownfieldSpec` / `common.CompareGreenfieldSpec` (never raw `proto.Equal` / `reflect.DeepEqual` on unmasked `a.actual` containing output-only/unmapped fields); verify explicit comparison lists include new mutable fields, `UpdateMask` accurately lists changed proto paths, and `structuredreporting.ReportDiff(ctx, report)` is called before `Update` RPCs.
    *   **LRO Waits & Status Updates**: Wait on LROs (`op.Wait(ctx)`) in `Create`/`Update`/`Delete`, and update status (`ObservedState`, `ExternalRef`) on both mutating and no-op `Update` paths.
*   **Reference Canonicalization, Controller Logic & Shared Utility Policy** `[judgment-required]`:
    *   **`projectRef`**: Check real GCP responses in `_http.log` to see if GCP accepts project ID on input and returns project number in GET/paths (or vice versa), and verify comparison resolves/canonicalizes ID <-> number to avoid infinite update loops.
    *   **Network references**: Check real GCP responses to see if GCP accepts a full network URI and returns a short network name (or project-number URI), and verify canonicalization (`CanonicalizeNetworkValue`, trimming compute URI prefixes) before diffing.
    *   **Controller diff audit**: Summarize why `*_controller.go` changed and verify edge cases (e.g., validation relaxations when old and new fields coexist, silent lookup-failure fallbacks, enum `""`/`*_UNSPECIFIED` handling in custom compare logic).
    *   **Shared utility policy**: Check against existing `common` helpers (`common.NormalizeReferences`, `common.NormalizeManagedComputeURIs`, `common.CompareBrownfieldSpec`), **but do NOT block PRs asking contributors to create new shared utility functions** (defer extraction to a separate code-cleaner pass once tests exist).

---

## Phase 2: E2E Fixtures, Behavioral Backward Compatibility, Ratcheting & Harness Integrity

*   **New Fixture Coverage & Conventions** `[partially deterministic-candidate]`:
    *   New fields must be covered in `create.yaml` and `update.yaml` (if mutable) under `pkg/test/resourcefixture/testdata/basic/<service>/<version>/<kind>/` (`dependencies.yaml` if refs exist; multiple fixtures if mutually exclusive/`oneOf`; omit `spec.resourceID` when equal to `metadata.name`).
*   **Real-GCP Execution & Audit Probe Verification** `[partially deterministic-candidate]`:
    *   Verify real-GCP tests were executed with **`RECORD_AUDIT_PROBE=1 hack/record-gcp`**: check that `_http.log`, `_http_mock.log`, `_http_report.md`, `_identities.yaml`, `_generated_object_<testname>.golden.yaml`, and `_audit_probe.log` are committed, and that expected dynamic diffs (timestamps, IDs, hashes) exist between `_http.log` and `_http_mock.log`. If real and mock logs are 100% identical or `_audit_probe.log` is missing, flag to confirm real-GCP execution with `RECORD_AUDIT_PROBE=1`.
    *   Verify the PR description documents the `GCP_PROJECT_ID` and UTC start/end timestamps of the real-GCP recording run, and confirm no edits to `apis/`, `pkg/controller/direct/`, or `go.mod` occurred *after* the last `_http.log` recording without re-recording.
*   **Omitted / Unset Field Contract** `[judgment-required]`:
    *   Under KCC's default contract, omitting or removing an optional field from `spec` leaves it unmanaged (preserving the live GCP value is expected, **not** a bug or "silent no-op").
    *   Do **not** request changes asking the author to make omitting a field clear it in GCP (e.g., via ad-hoc `updateMask` clearing logic); if the PR or issue specifically requires explicit unset/clearing semantics, escalate to a human for separate design.
    *   If the PR description *does* make claims about unset behavior (e.g., under `### Unset Behavior`), verify those claims match the actual controller, mapper, and GCP API behavior.
*   **Upgrade Backward Compatibility (Non-Alpha CRDs)** `[partially deterministic-candidate]`:
    *   If the CRD is `v1alpha1`-only: N/A.
    *   If the CRD has a non-alpha version (`v1beta1` or `v1`):
        *   On `step/tf-field-implement` (before `step/tf-field-compat` has run in a grouped `kcc-tf-field` PR): verify static upgrade safety (server-default handling, proto3 `nil`-vs-zero diffing, no leaked defaults in existing fixtures) and note that `step/tf-field-compat` will run the live upgrade test next.
        *   Once `step/tf-field-compat` (or `step/tf-field-direct` for dual-controller kinds) has run, or on a standalone PR: verify `hack/tf-compat-test/run.sh --target real` ran against a pre-PR fixture omitting the new field(s) (`old CRD + old controller -> kill -> new CRD + new controller`) and confirmed `>= 1` successful GCP read, `Ready=True` (`UpToDate`), **zero** `Update`/`Patch`/`Put`/`Post`/`Delete` API requests, and emitted the `COMPAT_UPGRADE_VERIFIED` Cloud Logging marker.
*   **Behavioral Backward Compatibility on Existing `<Kind>` Fixtures** `[partially deterministic-candidate]`:
    *   **Re-run existing tests**: Verify all existing test fixtures for `<Kind>` were re-run after PR changes (`dev/ci/presubmits/tests-e2e-fixtures-suite <service>` / `hack/compare-mock`, and assess whether real-GCP behavior is impacted).
    *   **`POST` (Create) invariance**: Verify the new field does **not** appear in `POST` request payloads in existing fixtures' HTTP logs (`_http.log` / `_http_mock.log`)—unset fields must not leak defaults or zero values.
    *   **`PATCH` / `PUT` (Update / Re-reconcile) invariance**: Verify the new field does **not** appear in `PATCH`/`PUT` requests (or `updateMask`) in existing fixtures' HTTP logs **unless** special controller handling was intentionally added **with proper inline comments** explaining why.
*   **E2E Re-Reconciliation Gate (`tests/e2e/ratcheting.go`)** `[deterministic-candidate]`:
    *   Never trust a passing steady-state / no-op test result until verifying `ShouldTestRereconiliation` in `tests/e2e/ratcheting.go` actually executed `RERECONCILE` (and SSA on create) for this resource or new fixture.
    *   If `<Kind>` is still globally exempted (`return false`) in `ShouldTestRereconiliation`, require opting in the new feature fixture(s) by `testName` (like `SQLUser` / `BigQueryDataset` in `ratcheting.go`), and re-recording (`hack/record-gcp` then `hack/compare-mock`) if SSA changes create payloads.
*   **MockGCP Alignment, Normalizers & Log Behavioral Audit** `[judgment-required]`:
    *   **No standalone `*_test.go` in `mockgcp/`**: Mock services are verified via `hack/compare-mock` and `TestGoldenLogAlignment`.
    *   **MockGCP alignment in the same PR**: MockGCP must implement the new fields (even in later review rounds), with `_http.log` and `_http_mock.log` matching on presence, values, `PATCH` payloads/`updateMask`, and server-populated fields (and `_http_old_controller*` vs direct aligned if dual-controller).
    *   **New fixture `POST` omission check**: Fields unset in `create.yaml` must **not** appear in `POST` Create payloads in either `_http.log` or `_http_mock.log`.
    *   **`mockgcp/.../normalize.go` scope**: `Previsit` must be URL-scoped to `<service>.googleapis.com` and must **not** add normalization rules for out-of-scope fields.
    *   **`tests/e2e/normalize.go` scope**: KRM golden object normalizers (`buildKRMNormalizer`) must match `mockgcp` placeholders and be strictly path-gated to the added fields.
    *   **Error-flow audit & human posterity**: Whenever an error appears in `_http.log` (e.g., `409 Conflict` during post-create `reconciling: true` or `PERMISSION_DENIED`), verify it is not a broken normal flow and ensure non-obvious GCP/test behavior is documented inline for future human readers.
*   **Shared Harness Changes Strictly Minimized** `[judgment-required]`:
    *   Any PR edits to shared test/validation harnesses (`pkg/test/httplogreport/specdiff/differ.go`, `pkg/test/resourcefixture/golden_alignment_test.go`, `tests/e2e/harness.go`, etc.) are high-risk and **must be minimized to only impact the added feature**:
        *   In `differ.go`: Reject open-ended `${...}` wildcards or loose `strings.Contains` ref matchers across all resources; require explicit allowlists or dependency-backed placeholder matching and exact segment/ID matching.
        *   In `golden_alignment_test.go`: Reject `delete(...)` masking unrelated fields instead of fixing `mockgcp` in the PR, and require any service-specific retry/reconciling filter to be narrowly scoped (not global across all resources/HTTP methods) with clear inline comments.
        *   Explicitly distinguish which harness edits are safe to keep vs. what must be narrowed or moved to `mockgcp`.

---

## Phase 3: Final Synthesis — Release Note, Cleanliness & Ad-Hoc Test Policy (Run Last)

Run this phase **only after completing Phases 1 and 2** so you evaluate the release note with full awareness of schema, `static_config.go`, controller logic, and tests.

*   **Release Note Verification** `[partially deterministic-candidate]`:
    *   Verify there is **only one** ` ```release-note ` block in the PR description (`dev/tasks/gather_release_notes.py` only parses the first block, so additional blocks are silently dropped), that it lists each added field with its KRM path (`<ResourceKind>: Added support for <field_path>.`), and that it never links to non-existent `v1alpha1` resource docs.
    *   **TF/DCL-defaulted brownfield warning**: If `DefaultController` in `pkg/controller/resourceconfig/static_config.go` is `Terraform` or `DCL` (not `Direct`) **and** this PR is a Direct-only addition (does not also patch the default TF/DCL controller), verify the `release-note` explicitly warns that the added field(s) are **silently ignored** under the default controller unless `alpha.cnrm.cloud.google.com/reconciler: direct` (or a `ConfigConnectorContext` override) is configured. *(Do NOT ask the contributor to edit CRD field descriptions for this.)*
*   **Contributor Cleanliness Policy** `[judgment-required]`:
    *   Pure cleanliness nits (e.g., pure generated nested structs placed in `*_types.go` instead of `types.generated.go`, redundant `if` guards in `*_mappings.go` that preserve behavior, manual mappers that are logically identical to generated mappers):
        *   **Agent contributor**: Flag unconditionally.
        *   **Human contributor**: Flag **only** during the **1st or 2nd round of review** *and* when the contributor has addressed **at most one round** of feedback in general.
*   **No Ad-Hoc Tests Policy** `[judgment-required]`:
    *   Do **not** ask contributors to add random/ad-hoc unit or framework tests for systemic gaps (e.g., the 4-case boolean suite, shared harness improvements, or utility refactoring)—only ask contributors to add/update tests when an **actual bug** is detected for them to fix.

---

## Standard Review Summary Template

```markdown
### Direct New Field Review Results

* **Declarative Semantics & Side Effects**: [Pass / Flagged for Human Design / Uncertain]
* **Backward Compatibility (no breaking changes)**: [Pass/Fail]
* **Proto / SDK & CRD Schema / Types**: [Pass/Fail]
* **Mappers, Fuzzers & Controller (`mapCtx.Err()`, Diffs, Refs)**: [Pass/Fail]
* **Real-GCP (`_audit_probe.log`, Window), Behavioral Backward Compat & `ratcheting.go`**: [Pass/Fail]
* **Omitted / Unset Field Contract**: [Pass / Needs Human Design / Fail]
* **Upgrade Backward Compatibility (Non-Alpha)**: [Pass / Pending `step/tf-field-compat` / Fail / N/A (alpha-only)]
* **MockGCP Alignment & Shared Harness Minimization**: [Pass/Fail]
* **Release Note (Final Check)**: [Pass/Fail]

#### Actionable Findings (Blockers):
1. [File/line, exact issue, and fix]

#### Non-Blocking Notes (Respecting Cleanliness Threshold):
- [Optional cleanliness or edge-case notes]
```
