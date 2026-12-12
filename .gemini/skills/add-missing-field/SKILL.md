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

3. **Update the Mappers and Controller Reconciliation**
   - **Mappers (`mapper.go` / `_mappings.go`)**:
     - If the resource uses handwritten mappers, add the appropriate logic to convert between the Kubernetes resource (`KRM`) and the GCP API (`API`).
     - Note that if the root `Spec` or `ObservedState` has a handwritten mapping function (e.g., `_FromProto` and `_ToProto`), you must manually add the mapping for the new field there, even if it's a top-level field.
     - Check `mapper.generated.go` for blocks starting with `/* found existing non-generated mapping function ... */`. If the generator skipped a parent mapper, it may also skip nested types and leave comments like `// MISSING: <Type>`. You will need to manually write `_FromProto` and `_ToProto` functions for these missing nested types.
     - **Symmetrical Mapping:** We almost always want to update the `ToProto` and `FromProto` methods symmetrically so that they round-trip cleanly. For `ObservedState`, keep `ObservedState_FromProto` and `ObservedState_ToProto` symmetrical if `ObservedState_ToProto` is manually implemented or used by `FuzzStatus`.
     - `mapper.generated.go` can provide a good reference if `generate.sh --include-skipped-output` is used.
   - **Backwards Compatibility & Defaulting**:
     - **Avoid Destructive Static Defaulting:** Avoid statically defaulting an omitted (`nil`) field if existing GCP resources can have a different value. Adding a new field to a CRD must never break existing live GCP resources; unspecified fields must parse as `nil`.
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

5. **Create a Test**
   - Find existing tests under `pkg/test/resourcefixture/testdata/basic/<service>/<version>/<kind>/`.
   - If the new field can be added to an existing test without conflict, do so (add to `create.yaml`, and `update.yaml` if mutable).
   - If the new field requires a specific setup (e.g., cross-instance replication requires two instances), create a new test folder with `create.yaml` (and `dependencies.yaml` if needed).

5b. **Remove from Ratcheting Exclusions (MANDATORY)**
   - Before running the test cases against real or mock GCP, you **MUST** ensure the target resource is removed from the ratcheting exclusion list in `tests/e2e/ratcheting.go`. This enables the re-reconciliation test step, which is a fundamental use case KCC resources must support.
   1. Open `tests/e2e/ratcheting.go`.
   2. Locate the function `ShouldTestRereconiliation`.
   3. Locate the `switch` statement that checks `primaryResource.GroupVersionKind()`.
   4. If there is a `case` block for your target resource's `GroupKind`, remove that `case` line from the switch statement.

6. **Real GCP Recording & Mock Alignment**
   - Delegate real GCP recording and mock alignment to the **`match-mockgcp-with-realgcp`** skill:
     1. Record live traffic against real GCP:
        ```bash
        hack/record-gcp pkg/test/resourcefixture/testdata/basic/<service>/<version>/<kind>/[testname]/
        ```
     2. Match mock behavior:
        ```bash
        WRITE_GOLDEN_OUTPUT=1 hack/compare-mock pkg/test/resourcefixture/testdata/basic/<service>/<version>/<kind>/[testname]/
        ```
   - Note that test paths may use the full kind name (e.g., `memorystoreinstance` instead of `instance`).
   - Also note that the test will still report a failure if the golden files were modified (this is expected behavior to highlight the diff).
   - Review the generated `_http.log` and `_generated_object...golden.yaml` for correctness.

7. **Update mockgcp (If Needed)**
   - If the tests fail because mockgcp doesn't support the field, implement a stub in mockgcp (guided by `match-mockgcp-with-realgcp`).
   - This stub just needs to behave reasonably so tests pass; full realgcp parity will be checked in separate E2E testing.

8. **Run Pre-PR Checks & API Checks**
   - Run API checks:
     ```bash
     go test -v ./tests/apichecks/...
     ```
   - Run pre-PR checks:
     ```bash
     make ready-pr
     ```

9. **Reference Mapping Tips**
   - **Use Capital Acronyms**: If you add a reference like `KMSKeyRef`, naming it all-caps `KMSKeyRef *refs.KMSCryptoKeyRef` instead of `KmsKeyRef` allows the controller builder to automatically identify it as a reference field and generate its mapping logic.
   - **Annotate Reference Fields**: Always add the `// +kcc:proto:field=<GCP_PROTO_PATH>` annotation to reference fields in `_types.go` (e.g., `// +kcc:proto:field=google.cloud.redis.cluster.v1.Cluster.kms_key`) so the generator knows exactly how to map it to the underlying protobuf schema.
   - **Automatic vs. Manual Reference Resolution**:
     - If the controller calls `common.NormalizeReferences(ctx, reader, obj, nil)` in `AdapterForObject`, reference resolution is handled automatically before mapping—no manual `refs.Resolve...` call is needed.
     - Manual `refs.Resolve...` calls (e.g., `refs.ResolveKMSCryptoKeyRef`) inside `AdapterForObject` are only needed if the controller does not use `common.NormalizeReferences`.
   - **Pointers in Proto Binding (`usesPointersInProtoBinding`)**: In proto3, optional string fields generated by protoc map to `*string` Go pointers. Since KCC's generator has a hardcoded list of services that use pointers (`usesPointersInProtoBinding`), if the service you are updating is not on that list, the generator will attempt to map the reference field as a direct string value (resulting in `out.KmsKey = in.KMSKeyRef.External`, which fails to compile because it expects a `*string`). To resolve this, you must write a custom handwritten spec mapper (`Spec_ToProto` and `Spec_FromProto`) inside `cluster_mapper.go` or similar to handle the pointer assignment (`out.KmsKey = &in.KMSKeyRef.External`) correctly.

10. **Create the PR with a Release Note**
    - Include a `release-note` block in the PR description, one line per added field, using the KRM field path:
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
    - The PR will be reviewed against `.gemini/skills/reviewgen-direct-new-field/SKILL.md`. Ensure all criteria (pointer types, fuzzer coverage, mapper symmetry, E2E fixtures, ratcheting, mockgcp alignment, and release notes) are satisfied.

11. **Improve this Skill & Journaling**
    - If you found steps in this skill that were missing, wrong, or could be clearer, update this `SKILL.md` directly.
    - Record observations that are service- or SDK-specific (e.g. API quirks, unusual proto structures, or gotchas) in `.gemini/journals/<service>.md` following the `kcc-agentic-journaler` skill.
