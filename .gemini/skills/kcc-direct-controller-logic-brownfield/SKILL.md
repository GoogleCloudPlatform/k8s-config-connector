---
name: kcc-direct-controller-logic-brownfield
description: Implement the core reconciliation logic (Adapter) and E2E fixtures for a direct controller migrating from legacy
---

# KCC Direct Controller Logic Implementer for Brownfield resource

This skill guides the implementation of the `Adapter` interface

## Inputs
- `resource_kind`: The KCC Kind.
- `service_name`: The GCP service name (short, e.g., `apigee`).
- `api_version`: The KCC API version.

## Workflow

1.  **Implement Adapter Logic**:
    Update `pkg/controller/direct/<service>/<resource_lower>_controller.go`.
    - Implement `Find`, `Create`, `Update`, and `Delete`.
    - Use the generated mappers and manual mappers as needed.
    - Ensure correct error handling (e.g., handling 404s in `Find`).
    - **Desired Object in Adapter (`desired`)**: The `Adapter` struct MUST store the KRM object (`desired *krm.<Kind>`) rather than the GCP API/Proto object. Do NOT convert `spec` to GCP API/Proto types in `AdapterForObject`. Do NOT store both `desired` and `desiredpb`. Instead, perform mappings on-demand inside `Create` and `Update` methods as needed.
    - **Service-Generated Resource IDs**: If the brownfield resource has a service-generated resource ID, see the `kcc-direct-service-generated-id` skill for mandatory identity and reconciler rules (including `Find()` pre-check guards, `Create()` request handling, and `GetIdentity()` comparison rules).
    - **Labels in Brownfield Direct Controllers**: If the brownfield resource supports GCP labels, see the `kcc-direct-brownfield-labels` skill to properly map and reconcile labels using `metadata.labels` instead of `spec.labels`, preventing empty payloads, update mask issues, and untested fixtures.
    - **Mandatory `status.externalRef` on Create and Update**: If the CRD defines `status.externalRef`, the controller MUST set `status.ExternalRef` on every success path:
      * In `Create()`, set `status.ExternalRef = direct.LazyPtr(a.id.String())` (or the server-assigned ID) before calling `op.UpdateStatus`.
      * In `Update()`, set `status.ExternalRef` on both mutating update paths AND on no-diff / no-op branches (`len(paths) == 0` or `!diffs.HasDiff()`). Never return `return nil` without updating status on no-diff paths, as acquired or pre-existing resources reconcile through `Update()` and depend on this to populate `status.externalRef`.
      * **Canonical ExternalRef Format**: When GCP returns a canonical resource name (e.g., containing a project number instead of a project ID in `Name`, or a server-assigned full URI), call `a.id.FromExternal(actual.Name)` in both `Create()` and `Update()` before setting `status.ExternalRef = direct.LazyPtr(a.id.String())`.
      * **Never Set `status.externalRef` on Not Found**: In `Find()`, if the resource does not exist in GCP, return `false, nil` without touching status. Never set `status.externalRef` before or when a resource is not found.
      * **Do NOT Set `status.externalRef` in `Export()`**: `Export()` translates GCP state into KRM spec; runtime status (including `status.externalRef`) is populated exclusively during `Create()` and `Update()`.
    - **Full-Replacement `PUT` Controllers (`common.MergeUnsetFields`)**: If a resource's GCP API uses a full-replacement `PUT` (without `update_mask` support), building the `PUT` payload from raw `a.desired.Spec` drops unset fields that exist on the server (wiping server defaults or out-of-band configurations). In `Update()`, when diffs are detected, merge omitted spec fields from `a.actual` into `desired.Spec` using `common.MergeUnsetFields` before calling `<Kind>Spec_ToProto`.
    - **Compute Engine LRO `Wait` Operations**: In Compute controllers using `GlobalOperationsClient.Wait`, regional `Wait`, or zonal `Wait`, the `Wait` RPC returns `(*computepb.Operation, error)` with `err == nil` on timeout (~2m server timeout) before the operation reaches `DONE`, and also returns `err == nil` when the LRO failed asynchronously (`waitedOp.GetError() != nil` or `waitedOp.GetHttpErrorStatusCode() >= 400`). Discarding the returned operation (`_, err := ...`) silently ignores async failures. Controllers must loop `Wait` until `op.GetStatus() == computepb.Operation_DONE` (respecting `ctx.Err()`), and return an error if `op.GetError() != nil` or `op.GetHttpErrorStatusCode() >= 400`.
    - **No Standalone Unit Tests & Do Not Modify Test Harnesses**: Do NOT create standalone `*_test.go` or `*_mappings_test.go` files inside `pkg/controller/direct/<service>/` or `mockgcp/mock<service>/`. Never add global exclusions or field deletions in `pkg/test/resourcefixture/golden_alignment_test.go` or modify shared test harnesses (such as `hack/tf-compat-test/` or `tests/e2e/acquire.go`) to mask mock differences or test failures. Keep all normalizations strictly scoped to `mockgcp/mock<service>/normalize.go`.
    - **Proto Comparison & Output-Only Fields in `Update()`**: Never compare raw `a.actual` or its sub-messages directly against `desiredPb` using `proto.Equal` or `reflect.DeepEqual` when `a.actual` contains output-only or unmapped (`// MISSING:` in `*_ToProto`) fields (such as `etag`, `update_time`, `granted_value`, `next_scheduled_backup_time`, `endpoint_uri`, etc.). Always use `common.CompareSpecifiedSpec` / `common.CompareSpecifiedSpecAndLabels` (passing `common.WithSortAllListFields()` by default for brownfield resources), or mask `actual` by round-tripping through `<SubMsg>_ToProto(mapCtx, <SubMsg>_FromProto(mapCtx, actualSub))` / clearing output-only fields on a `proto.Clone` before calling `proto.Equal`. See the `kcc-direct-proto-comparison` skill for full rules (`CompareOption`s, `WithFineGrained()`, and `unmerged desired` vs. `MergedDesired` payload rules).

2.  **Record Real GCP Baseline**:
    You **MUST strictly follow** the [`record-real-gcp`](.gemini/skills/record-real-gcp/SKILL.md) skill to remove ratcheting exclusions, discover affected test fixtures, and record authentic GCP golden logs (`_http.log`).

    - **Diagnosing and Resolving Re-Reconciliation Diff Bugs**:
      If the re-reconciliation step fails or produces unexpected write operations (`PATCH`/`PUT`) in `_http.log`:
      * **Omitted / Unspecified Fields**: If unexpected diffs come from fields omitted (`nil`) in KRM where GCP returns defaults or live values, then use `common.CompareSpecifiedSpec` (or `common.CompareSpecifiedSpecAndLabels`) so omitted KRM fields adopt `actual` values before diffing. Note that explicit empty collections (`[]T{}`, `map[K]V{}`) are preserved rather than overwritten, and ordered list elements only inherit omitted nested fields when all set fields at that index already match `actual` (before `normalizeProtoForDiff`).
      * **Link / Format Normalization**: If the server returns values in a different format than KRM (e.g., relative paths or project numbers instead of project IDs), then canonicalize both sides in the `normalizeProtoForDiff` callback passed to `CompareSpecifiedSpec` (which runs on cloned diff copies without mutating `MergedDesired`).
      * **Slice / List Ordering**: If diffs are caused by unordered repeated fields returned in a different order than KRM, then pass `common.WithSortAllListFields()` (the brownfield default) to `CompareSpecifiedSpec`, or use `common.WithUnorderedListPaths(...)` / `common.WithOrderedListPaths(...)` to sort only unordered paths while leaving order-sensitive lists untouched.
      * Re-run [`record-real-gcp`](.gemini/skills/record-real-gcp/SKILL.md) after refining the adapter.

3.  **Verify and Align with MockGCP**:
    You **MUST strictly follow** the [`match-mockgcp-with-realgcp`](.gemini/skills/match-mockgcp-with-realgcp/SKILL.md) skill to align MockGCP behavior, generate `_http_mock.log` and golden snapshots (`_generated_object_*.golden.yaml`), and confirm all fixtures pass `TestGoldenLogAlignment`.

    > [!WARNING]
    > **BROWNFIELD MOCKGCP ALIGNMENT RULES:**
    > When building brownfield controllers, you MUST align your controller logic to match the existing MockGCP and GCP behavior baselines.
    > DO NOT modify MockGCP implementations to fix brownfield controller discrepancies. If a discrepancy is encountered in MockGCP during brownfield migration, it indicates a test coverage or fixture gap that must be escalated/treated separately rather than patched inline.

    > [!WARNING]
    > **WHENEVER A TEST CASE IS UPDATED, WE MUST RECORD REAL GCP LOGS AGAIN.**
    > If you make any modifications to a test case configuration or manifest files (such as `create.yaml`, `update.yaml`, or `dependencies.yaml`), or modify the controller's live GCP API request structures, you **MUST** run the test case against real GCP (`hack/record-gcp` or with `E2E_GCP_TARGET=real`) to regenerate the authentic `_http.log` baseline before comparing or committing any mock log changes. Do not attempt to manually edit the logs or bypass recording live traffic.
    >
    > **Do NOT re-run real GCP for log normalization or mock alignment**: Run-to-run variations (e.g. LRO polling counts, dynamic timestamps, tokens, or cookies) should be normalized in `tests/e2e/normalize.go` or MockGCP normalizers without re-recording against live GCP. Mock alignment is done exclusively with `hack/compare-mock`.

    - **Iterative Adapter Fixes**: If there are discrepancies between legacy and direct controller behavior, iteratively refine `Adapter` methods (`Find`, `Create`, `Update`, `Delete`) and re-verify using the [`match-mockgcp-with-realgcp`](.gemini/skills/match-mockgcp-with-realgcp/SKILL.md) skill.

    - **Diff Analysis & Behavioral Alignment Workflow**:
      If there are any errors or discrepancies between the legacy reconciler and the direct reconciler behavior (indicated by the test failing or having incorrect updates in `_http.log` or golden objects), iteratively update your direct controller.
      
      Analyze the following generated diff files to identify and fix alignment issues:

      **1. HTTP Traffic Diffs (`_http.diff` / `_http_mock.diff`)**
      *   **Purpose**: Compares HTTP requests/responses between legacy (`_http_old_controller.log`) and direct controllers (`_http.log`).
      *   **Analysis Checklist & Remediation**:
          *   **Payload & Field Parity**: Identify missing or extra fields in the request JSON payload compared to legacy. Ensure fields sent by the legacy controller are properly mapped in the direct controller. Fix mappers or adapter logic to align payload contents.
          *   **Update Strategies & Masks**: Verify whether `Update` uses correct HTTP verbs (`PATCH` vs `PUT`) and sends accurate `updateMask` parameters. Adjust diffing logic or update paths to match legacy behavior.
          *   **Call Sequences & Redundant Writes**: Ensure create/update flows do not perform unnecessary intermediate API calls or fail to wait on asynchronous LRO operations. 

      **2. Final KRM Object Diffs (`_final_object.diff`)**
      *   **Purpose**: Compares final KRM object state (`_final_object_old_controller.golden.yaml` vs `_generated_object_<fixture>.golden.yaml`).
      *   **Analysis Checklist & Remediation**:
          *   **Status & Observed State**: Verify `status` and subfield mappings accurately mirror or improve upon legacy status fields without dropping critical output attributes. Update status mapping in the Adapter to retain expected fields.
          *   **Conditions & Readiness**: Verify condition reasons (`UpToDate`, `Ready`) match standard expectations.
          *   **Annotations & External References**: Ensure external IDs and referenced resource URIs conform to canonical identity formats.

      **3. Export Diffs (`_exported_object.diff`)**
      *   **Purpose**: Compares export outputs between legacy exporter (`_exported_old_controller.golden.yaml`) and direct controller exporter (`_exported.yaml`).
      *   **Analysis Checklist & Remediation**:
          *   Confirm that export generation produces equivalent, deployable KRM specs and retains identical spec field representations. Fix `AdapterForURL` and export mapping logic to maintain fidelity.

      **Categorizing Diffs: Intentional vs. Regression**
      Distinguish between acceptable improvements and regressions that must be fixed:
      *   **Acceptable / Expected Diffs**:
          *   Adopting modern direct conventions (e.g., standard Identity v2 / `external` fields, improved condition messages, structured error details).
          *   Direct controller leveraging native Google Cloud client SDK semantics over raw Terraform provider conversions.
      *   **Unacceptable Diffs (Regressions to Fix)**:
          *   Dropped fields in request/response payloads.
          *   Spurious update diffs during steady-state re-reconciliation (violating 0-write re-reconciliation).
          *   Missing status attributes previously consumed by downstream controllers or end users.

      Focus on the **Adapter** implementation:
      - `desired`: The Adapter MUST store the KRM object (`*krm.<Kind>`) in its `desired` field, not the GCP API/Proto representation. Avoid premature mapping in `AdapterForObject`.
      - `Find`: Check if fields are correctly read, populated, and mapped from the GCP SDK response.
      - `Create` / `Update`: Ensure fields are correctly mapped from the KRM `desired` object to the GCP SDK request and correct APIs are called. Pay attention to differences in Patch/Put calls due to incorrect diffing logic in the Update method.
      - `Delete`: Check that deletion logic works and returns correct status/error code.
      
      If a fix is needed in any place other than the Adapter in the controller code, please carefully asses it and make a well scoped change.

      Run comparison/recording commands again after making updates to verify if the changes resolve the issues. Repeat until the tests pass and the updated golden files and HTTP logs accurately match expectations.

## Journaling
Append any reconciliation alignment issues to `.gemini/journals/<service>.md` using the format described in the `kcc-agentic-journaler` skill.
