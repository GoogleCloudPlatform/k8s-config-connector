---
name: add-missing-field
description: Guides through adding a missing field to a GCP resource managed by KCC using the "direct" controller approach.
---

# Skill: Add Missing Field

This skill guides an automated agent through adding a missing field to a GCP resource managed by KCC using the "direct" controller approach.

## Pre-requisites & Pre-checks
- **Verify Direct Controller**: Ensure the target resource is managed by a **Direct** controller (check `pkg/controller/resourceconfig/static_config.go` or look for `pkg/controller/direct/<service>/`). For legacy resources managed via Terraform or DCL, use the `update-terraform-fields` skill instead.
- **SDK Freshness**: Check that the field exists in `.build/third_party/googleapis/` and the Go SDK in `go.mod`. If missing or outdated, update the client library first using the `update-client-library-version` skill.
- **Resource & Field Identification**: Know the KCC API Group and Resource name. Identify the missing field from the issue description or fuzzer output (e.g. `f.Unimplemented_NotYetTriaged(".cross_instance_replication_config")`).
- **Spec vs. ObservedState Split**: Determine whether the field is **Spec** (user-configurable input) or **ObservedState / Status** (output-only / read-only):
  - **Spec fields**: Placed in `<Kind>Spec` and registered with `f.SpecField(...)`. They represent user-configurable inputs, require symmetrical mapping (`ToProto` and `FromProto`), controller update/diff handling, and E2E test fixture coverage.
  - **ObservedState fields**: Placed in `<Kind>ObservedState` and registered with `f.StatusField(...)`. Keep `ObservedState_FromProto` and `ObservedState_ToProto` symmetrical if `ObservedState_ToProto` is manually implemented or used by `FuzzStatus`. Note that output-only fields do not need `Update`, `UpdateMask`, or equality diff logic.

## Steps

1. **Add the field to the types file (`types.generated.go` vs. `<message>_types.go`)**
   - Locate the type definitions for the resource (under `apis/<service>/<version>/`).
   - Check if the field represents a resource reference (GCP URI, URI fragment, resource name, or service-generated identifier). If so, prefer a KCC reference field (e.g., `InstanceRef *refs.MemorystoreInstanceRef`) instead of a raw `*string`.
   - **Types Decision Tree**:
     - **If adding a Reference Type (`*refs.<Kind>Ref`)**:
       - If the parent struct is in `<message>_types.go`, add the reference field directly there.
       - If the parent struct is generated in `types.generated.go`, move the **entire parent struct definition** from `types.generated.go` to `<message>_types.go` and update the field to use the reference type (e.g., `*refs.<Kind>Ref`).
     - **If adding a Non-Reference Type**:
       - If the parent struct is already in the manual `<message>_types.go` file, add the field manually there.
       - If the parent struct is generated (not in `<message>_types.go`), do not add it manually—let codegen add it to `types.generated.go` rather than defining it manually (run code generation in Step 4).
   - **Field Annotations & Conventions**:
     - Add `// +optional` to denote optional KRM fields.
     - Add `// +kcc:proto:field=<GCP_PROTO_PATH>` (e.g., `// +kcc:proto:field=google.cloud.redis.cluster.v1.Cluster.kms_key`) so the generator knows exactly how to map it to the underlying protobuf schema.
     - Follow KRM naming conventions (camelCase in Go, etc.).

2. **Update the Fuzzer**
   - Find the fuzzer file (e.g., `pkg/controller/direct/<service>/<resource>_fuzzer.go`).
   - Remove the missing field from `f.UnimplementedFields` or `f.Unimplemented_NotYetTriaged`.
   - Register the field as a spec or status field in the fuzzer:
     - `f.SpecField(".my_field")` for spec fields.
     - `f.StatusField(".psc_attachment_details")` for status / observedState fields.
   - If introducing a complex struct where some nested subfields are deferred, use `f.Unimplemented_NotYetTriaged(".parent.subfield")` to ignore them for now.

3. **Update the Mappers**
   - If the resource uses handwritten mappers (e.g., `mapper.go` / `_mappings.go`), add the appropriate logic to convert between the Kubernetes resource (`KRM`) and the GCP API (`API`).
   - Note that if the root `Spec` or `ObservedState` has a handwritten mapping function (e.g., `_FromProto` and `_ToProto`), you must manually add the mapping for the new field there, even if it's just a top-level field.
   - Check `mapper.generated.go` for blocks starting with `/* found existing non-generated mapping function ... */`. If the generator skipped a parent mapper, it may also skip nested types and leave comments like `// MISSING: <Type>`. You will need to manually write `_FromProto` and `_ToProto` functions for these missing nested types.
   - **Symmetrical Mapping:** We almost always want to update the `ToProto` and `FromProto` methods symmetrically so that they round-trip cleanly. If you map a field in `Spec_ToProto`, make sure to also map it in `Spec_FromProto`. For `ObservedState`, keep `ObservedState_FromProto` and `ObservedState_ToProto` symmetrical if `ObservedState_ToProto` is manually implemented or used by `FuzzStatus`.
   - Again, `mapper.generated.go` can provide a good reference if `generate.sh --include-skipped-output` is used.

3b. **Update Controller `Update()` Logic & Backward-Compat Safety**
   - Check `pkg/controller/direct/<service>/<kind>_controller.go` for explicit field comparisons, `updateMask` paths, reference resolution/normalization (`projectRef`, network URIs), and `mapCtx.Err()` checks.
   - **Critical backward-compatibility check (non-alpha CRDs)**: Ensure omitting the newly added optional field on an existing resource does **NOT** trigger spurious `Update`/`Patch` requests on upgrade:
     - Handle GCP server-populated defaults (e.g., via server-default normalization or `CompareBrownfieldSpec` / `CompareGreenfieldSpec`) so `nil` in KRM matches the live server default rather than diffing against a zero value.
     - For newly added `bool` fields, check proto nullability (`*bool` vs `bool`) so `nil` (unset) preserves live GCP state while explicit `false` is sent cleanly.
   - **Avoid Destructive Static Defaulting**: Avoid statically defaulting an omitted (`nil`) field if existing GCP resources can have a different value. Adding a new field to a CRD must never break existing live GCP resources; unspecified fields must parse as `nil`.
   - **Diffing and Controller `Update()` Guidance**:
     - When the new field is omitted (`nil`) in KRM `spec`, `Update()` must ensure it neither triggers a diff / enters `UpdateMask`, nor gets overwritten to zero on GCP if a parent struct is in `UpdateMask` (top-level mask) or the `Update` RPC has no `UpdateMask` (copy `actual`'s value onto the outgoing request proto in those cases).
     - Check the controller's update and diffing implementation:
       - `common.CompareGreenfieldSpec`: handles diffing, `UpdateMask`, and returning `mergedDesiredProto` automatically.
       - `common.CompareBrownfieldSpec`: handles diffing and `UpdateMask`, but does not return a merged proto—so manual copying from `actual` onto the request proto is still needed when sending nested structs under a top-level mask or maskless updates:
         ```go
         // Preserve live GCP state when KRM spec is unspecified
         if in.MyNewField == nil && actual.MyNewField != nil {
             out.MyNewField = actual.MyNewField
         }
         ```
       - Older controllers with custom `Update()` / diff logic (not using the `common` helpers): need manual updates to diffing, `UpdateMask`, and/or copying `actual` onto the request proto. In equality/diff logic (e.g., `<resource>_equality.go` / `Diff`), if the newly added field is omitted from the KRM spec, do not diff it (treat it as unmanaged).
   - **Optional Zero-Value Fields (`ForceSendFields` vs. Proto3 Go Pointers)**:
     - **Proto2 / Discovery-based REST SDKs** (such as Cloud SQL `google.golang.org/api/sql/v1beta4` or Compute): In SDKs where fields are value types with `omitempty`, explicitly configured zero-values (`false`, `0`) require adding the field name to `ForceSendFields`:
       ```go
       if in.SomeBoolean != nil {
           out.SomeBoolean = *in.SomeBoolean
           out.ForceSendFields = append(out.ForceSendFields, "SomeBoolean")
       }
       ```
     - **Proto3 / gRPC SDKs** (the vast majority of direct controllers): Field presence is natively represented via Go pointers (e.g., `*bool`). Non-nil zero-values (`false`, `0`) are automatically serialized and sent without `ForceSendFields`.

4. **Run `generate.sh`**
   - Run the code generator script (e.g., `./apis/<service>/<version>/generate.sh` or the global `dev/tasks/generate-types-and-mappers`) to regenerate CRDs and other boilerplate.
   - Confirm the new field appears in `types.generated.go` (if generated) and under `config/crds/resources/`.

4b. **Verify Fuzzer with Focused Tests**
   - To quickly verify that your mappers and fuzzer mapping logic are correct and round-trip successfully, run focused fuzzer tests using the `FOCUS` environment variable:
     ```bash
     FOCUS=MyResourceKind go test -v ./pkg/fuzztesting/fuzztests/... -run TestFocusedMappers
     ```
     *(For example: `FOCUS=ComputeNetwork go test -v ./pkg/fuzztesting/fuzztests/... -run TestFocusedMappers`)*

5. **Create or Update an E2E Test Fixture (New Field Coverage)**
   - Find existing tests under `pkg/test/resourcefixture/testdata/basic/group/version/kind/`.
   - **Mandatory field coverage**:
     - Cover the newly added `spec` field(s) in **`create.yaml`** (required).
     - Modify mutable newly added field(s) in **`update.yaml`** (required unless every new field is immutable; document immutability if omitted).
     - Prefer creating a dedicated fixture directory (leaving an existing minimal fixture *without* the new field untouched) so existing fixtures prove behavioral backward compatibility (`POST`/`PATCH`/`PUT` invariance when the new field is unset) and can be reused by the upgrade backward-compatibility test.
     - Include `dependencies.yaml` if the new field references other GCP resources, and omit `spec.resourceID` when equal to `metadata.name`.

5b. **Remove from Ratcheting Exclusions (MANDATORY)**
   - Before running the test cases against real or mock GCP, you **MUST** ensure the target resource is removed from the ratcheting exclusion list in `tests/e2e/ratcheting.go`. This enables the re-reconciliation test step, which is a fundamental use case KCC resources must support.
   1. Open `tests/e2e/ratcheting.go`.
   2. Locate the function `ShouldTestRereconiliation`.
   3. Locate the `switch` statement that checks `primaryResource.GroupVersionKind()`.
   4. If there is a `case` block for your target resource's `GroupKind`, remove that `case` line from the switch statement.

6. **Record Authentic Real-GCP Golden Output (MANDATORY)**
   - Run the fixture against **real GCP** with audit probing enabled **before** running `hack/compare-mock` (do NOT generate `_http.log` solely from MockGCP):
     ```bash
     RECORD_AUDIT_PROBE=1 hack/record-gcp "fixtures/^<testname>$"
     ```
   - This writes `_http.log`, `_generated_object_<testname>.golden.yaml`, `_identities.yaml`, `_http_report.md`, and `_audit_probe.log`, and emits a `RESOURCE_ACTUATED_AND_VERIFIED` audit marker in Cloud Logging (`kcc-e2e-actuation-audit`).
   - Record the `GCP_PROJECT_ID` used and the UTC start/end timestamps of the recording run for the PR description.
   - Inspect `_http.log` and `_generated_object_<testname>.golden.yaml` to verify the resource reaches `Ready=True` (`UpToDate`), has no unexpected 4xx/5xx mutation failures or retry storms, and reflects the newly added field(s). Commit the real-GCP baseline **before** running `hack/compare-mock`.

7. **Align MockGCP & Verify Full Service Group**
   - Run MockGCP comparison against the recorded real-GCP golden output:
     ```bash
     hack/compare-mock "fixtures/^<testname>$"
     ```
   - If MockGCP does not yet support the new field or differs from real GCP behavior, update the MockGCP handlers under `mockgcp/mock<service>/` until `_http.log` and `_http_mock.log` have **zero discrepancies on the newly added field(s)**.
   - Never mask discrepancies on the new field in `pkg/test/resourcefixture/golden_alignment_test.go`, and scope any `Previsit` normalizers in `mockgcp/mock<service>/normalize.go` to `<service>.googleapis.com`.
   - **No Standalone Unit Tests**: Do NOT create standalone `*_test.go` or `*_mappings_test.go` files inside `pkg/controller/direct/<service>/` or `mockgcp/mock<service>/`. Direct controllers and mappers are verified centrally via `TestFocusedMappers` in `pkg/fuzztesting/fuzztests` and the fixture test runner (`hack/record-gcp` and `hack/compare-mock`).
   - Run the full service group presubmit (`dev/ci/presubmits/tests-e2e-fixtures-suite <service>`) to confirm existing fixtures for `<Kind>` still pass with no unintended field leaks in `POST` or `PATCH`/`PUT` payloads.

7b. **Follow the Omitted / Unset Field Contract**:
   - **Default contract (unmanaged)**: If an optional field is not specified (or is removed) from `spec`, KCC leaves it unmanaged — preserving the live GCP value is expected, **not** a bug or "silent no-op".
   - Do **not** add custom unset/clearing hacks (`updateMask` clearing workarounds, custom sentinel defaults, etc.) during a standard field-addition PR.
   - If the user or issue **explicitly requests** unset/clearing semantics for a field, stop and flag it for separate human design.
   - If you mention unset behavior in the PR description (or if a field is immutable), state the actual behavior accurately without claiming unsupported clearing semantics.

8. **Run Pre-PR Checks & Non-Alpha Upgrade Backward-Compatibility Test**
   - Run local presubmit and API checks:
     ```bash
     make resource-docs
     dev/ci/presubmits/validate-generated-files
     dev/ci/presubmits/validate-untested-fields
     go test ./tests/apichecks/... -run TestCRDBackwardCompatibility
     FOCUS=<Kind> go test -v ./pkg/fuzztesting/fuzztests/... -run TestFocusedMappers
     scripts/validate-prereqs.sh
     ```
     (or `make ready-pr`).
   - **Upgrade Backward Compatibility (Non-Alpha CRDs — MANDATORY)**: If the CRD has a non-alpha version (`v1beta1` or `v1`), verify that upgrading from the base branch's CRD + controller to the PR's CRD + controller produces **zero** mutating GCP API calls on an existing resource omitting the new field by following `.gemini/skills/test-tf-field-backward-compat/SKILL.md` (`hack/tf-compat-test/run.sh --kind <Kind> --fixture <fixture-without-new-field> --reconciler direct --target real`). In the `kcc-tf-field` graph, this is executed in the dedicated `backward-compat` step inside the same grouped PR.

9. **Reference Mapping Tips**
   - **Use Capital Acronyms**: If you add a reference like `KMSKeyRef`, naming it all-caps `KMSKeyRef *refs.KMSCryptoKeyRef` instead of `KmsKeyRef` allows the controller builder to automatically identify it as a reference field and generate its mapping logic.
   - **Annotate Reference Fields**: Always add the `// +kcc:proto:field=<GCP_PROTO_PATH>` annotation to reference fields in `_types.go` (e.g., `// +kcc:proto:field=google.cloud.redis.cluster.v1.Cluster.kms_key`) so the generator knows exactly how to map it to the underlying protobuf schema.
   - **Automatic vs. Manual Reference Resolution**:
     - If the controller calls `common.NormalizeReferences(ctx, reader, obj, nil)` in `AdapterForObject`, reference resolution is handled automatically before mapping—no manual `refs.Resolve...` call is needed.
     - Manual `refs.Resolve...` calls (e.g., `refs.ResolveKMSCryptoKeyRef`) inside `AdapterForObject` are only needed if the controller does not use `common.NormalizeReferences`.
   - **Pointers in Proto Binding (`usesPointersInProtoBinding`)**: In proto3, optional string fields generated by protoc map to `*string` Go pointers. Since KCC's generator has a hardcoded list of services that use pointers (`usesPointersInProtoBinding`), if the service you are updating is not on that list, the generator will attempt to map the reference field as a direct string value (resulting in `out.KmsKey = in.KMSKeyRef.External`, which fails to compile because it expects a `*string`). To resolve this, you must write a custom handwritten spec mapper (`Spec_ToProto` and `Spec_FromProto`) inside `cluster_mapper.go` or similar to handle the pointer assignment (`out.KmsKey = &in.KMSKeyRef.External`) correctly.

10. **Create the PR with Release Note and Recording Window**
    - Include in the PR description:
      - **Real GCP Recording Details**: the `GCP_PROJECT_ID` used, UTC start/end timestamps of the `RECORD_AUDIT_PROBE=1 hack/record-gcp` run(s), and confirmation that `_audit_probe.log` is committed.
      - **Omitted / Unset Behavior (only if relevant)**: By default, omitted/removed optional fields remain unmanaged (preserving the live GCP value). If the issue specifically asks for explicit unset/clearing semantics, flag it for separate human design; if you include any `### Unset Behavior` note, make sure it accurately reflects the code and GCP API.
      - A single `release-note` block, one line per added field, using the KRM field path:
        ````
        ```release-note
        <ResourceKind>: Added support for <field_path>.
        ```
        ````
        For example:
        ````
        ```release-note
        BigtableTable: Added support for spec.columnFamily[].type.
        ```
        ````
    - The PR will be reviewed against `.gemini/skills/reviewgen-direct-new-field/SKILL.md`. Ensure all criteria (pointer types, fuzzer coverage, mapper symmetry, real-GCP E2E fixtures, ratcheting, mockgcp alignment, omitted/unset-field contract, and release notes) are satisfied.

11. **Workflow Feedback & Journaling (Do NOT Edit `SKILL.md` in Feature PRs)**
    - Do **not** edit any `SKILL.md` inside a feature PR (stray `SKILL.md` edits violate `kcc-tf-field` rules and are flagged out-of-scope by `assess-tf-field`).
    - Put general learnings or suggested skill improvements in a `Workflow feedback` section of the PR description so they can be folded into a separate PR.
    - Record resource- or service-specific gotchas in `.gemini/journals/<service_name>.md` (Tier 2 of `.gemini/skills/kcc-agentic-journaler/SKILL.md`).
