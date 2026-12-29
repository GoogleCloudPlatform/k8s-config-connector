---
name: add-missing-field
description: Guides through adding a missing field to a GCP resource managed by KCC using the "direct" controller approach.
---

# Skill: Add Missing Field

This skill guides an automated agent through adding a missing field to a GCP resource managed by KCC using the "direct" controller approach.

## Pre-requisites
- Know the KCC API Group and Resource name.
- Identify the missing field from the issue description or fuzzer output (e.g. `f.Unimplemented_NotYetTriaged(".cross_instance_replication_config")`).

## Steps

1. **Add the field to the `_types.go` file**
   - Locate the `_types.go` file for the resource (e.g., `apis/group/version/resource_types.go`).
   - Add the field to the `Spec` (for inputs) or `ObservedState` (for outputs) struct as appropriate.
   - If the type relies on autogeneration, you can use `types.generated.go` as a reference. Note that `types.generated.go` includes generated code for all types if `--include-skipped-output` is passed to the generate commands.
   - **Important:** If the field represents a GCP URI or URI fragment (e.g., the path to another resource), you should use a KCC reference field (e.g., `InstanceRef *refs.MemorystoreInstanceRef`) instead of a simple string.
   - Follow KRM naming conventions (camelCase in Go, etc.).

2. **Update the Fuzzer**
   - Find the fuzzer file (e.g., `pkg/controller/direct/group/resource_fuzzer.go`).
   - Remove the missing field from `f.UnimplementedFields` or `f.Unimplemented_NotYetTriaged`.
   - Register the field as a spec or status field in the fuzzer (e.g., `f.SpecField(".cross_instance_replication_config")` or `f.StatusField(".psc_attachment_details")`).
   - If there are subfields you aren't implementing yet, use `f.Unimplemented_NotYetTriaged` to ignore them for now.

3. **Update the Mappers**
   - If the resource uses hand-written mappers (e.g., `mapper.go`), add the appropriate logic to convert between the Kubernetes resource (`KRM`) and the GCP API (`API`). 
   - Note that if the root `Spec` or `ObservedState` has a handwritten mapping function (e.g., `_FromProto` and `_ToProto`), you'll need to manually add the mapping for the new field there, even if it's just a top-level field.
   - Check `mapper.generated.go` for blocks starting with `/* found existing non-generated mapping function ... */`. If the generator skipped a parent mapper, it may also skip nested types and leave comments like `// MISSING: <Type>`. You will need to manually write `_FromProto` and `_ToProto` functions for these missing nested types.
   - **Important:** We almost always want to update the `ToProto` and `FromProto` methods "symmetrically", so that they round trip. If you map a field in `Spec_ToProto`, make sure to also map it in `Spec_FromProto`.
   - Again, `mapper.generated.go` can provide a good reference if `generate.sh --include-skipped-output` is used.

3b. **Update Controller `Update()` Logic & Backward-Compat Safety**
   - Check `pkg/controller/direct/<service>/<kind>_controller.go` for explicit field comparisons, `updateMask` paths, reference resolution/normalization (`projectRef`, network URIs), and `mapCtx.Err()` checks.
   - **Critical backward-compatibility check (non-alpha CRDs)**: Ensure omitting the newly added optional field on an existing resource does **NOT** trigger spurious `Update`/`Patch` requests on upgrade:
     - Handle GCP server-populated defaults (e.g., via server-default normalization or `CompareBrownfieldSpec` / `CompareSpecifiedSpec`) so `nil` in KRM matches the live server default rather than diffing against a zero value.
     - For newly added `bool` fields, check proto nullability (`*bool` vs `bool`) so `nil` (unset) preserves live GCP state while explicit `false` is sent cleanly.

4. **Run `generate.sh` and Regenerate Go Client Types**
   - Run the code generator script (e.g., `./apis/group/vX/generate.sh` or the global `dev/tasks/generate-types-and-mappers`) to regenerate CRDs and other boilerplate.
   - Run `make generate-go-client` (or `make generate`) so `pkg/clients/generated/apis/<service>/` client types match the updated CRD types.

4b. **Verify Fuzzer with Focused Tests**
   - To quickly verify that your mappers and fuzzer mapping logic are correct and round-trip successfully, run focused fuzzer tests using the `FOCUS` environment variable:
     `FOCUS=MyResourceKind go test -v ./pkg/fuzztesting/fuzztests/... -run TestFocusedMappers`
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
   - **Use capital KMS**: If you add a reference like `KMSKeyRef`, naming it all-caps `KMSKeyRef *refs.KMSCryptoKeyRef` instead of `KmsKeyRef` allows the controller builder to automatically identify it as a reference field and generate its mapping logic.
   - **Annotate reference fields**: Always add the `// +kcc:proto:field=<GCP_PROTO_PATH>` annotation to reference fields in `_types.go` (e.g. `// +kcc:proto:field=google.cloud.redis.cluster.v1.Cluster.kms_key`) so the generator knows exactly how to map it to the underlying protobuf schema.
   - **Pointers in Proto Binding**: In proto3, optional string fields generated by protoc map to `*string` Go pointers. Since KCC's generator has a hardcoded list of services that use pointers (`usesPointersInProtoBinding`), if the service you are updating is not on that list, the generator will attempt to map the reference field as a direct string value (resulting in `out.KmsKey = in.KMSKeyRef.External`, which fails to compile because it expects a `*string`). To resolve this, you must write a custom handwritten spec mapper (`Spec_ToProto` and `Spec_FromProto`) inside `cluster_mapper.go` or similar to handle the pointer assignment (`out.KmsKey = &in.KMSKeyRef.External`) correctly.
   - **Resolve references in Controller**: Remember to call `refs.ResolveKMSCryptoKeyRef` inside the controller's `AdapterForObject` method (before mapping to proto) to fully resolve the reference to its external GCP URI.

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
