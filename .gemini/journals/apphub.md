# AppHub Service Journal

### 2026-07-24 AppHubServiceProjectAttachment Greenfield Controller Implementation
- **Context**: Greenfield direct controller implementation for AppHubServiceProjectAttachment (GVK: `apphub.cnrm.cloud.google.com/v1alpha1`, Kind: `AppHubServiceProjectAttachment`).
- **Problem**:
  1. `AppHubServiceProjectAttachment` is a completely immutable resource once created (no update RPC exists on the AppHub GCP Client). Standard direct controller templates expect mutable spec fields.
  2. The service project in the incoming spec can be a project ID or project number. However, the output returned from GCP always maps the service project to the project number (e.g., `projects/<number>`). This can lead to false positives in diff checks when reconciling an existing resource.
  3. During `AdapterForObject` operation, the standard identity parser `ParseAppHubServiceProjectAttachmentIdentity` fails for newly created resources because `status.externalRef` is initially empty.
- **Solution**:
  1. In `Update`, we performed a check on spec fields using a structured diff. If a diff was detected on any spec field, we returned a descriptive error stating that the resource is completely immutable and cannot be updated.
  2. We implemented a robust project-comparison function `compareServiceProjectAttachment` that uses `refs.ResolveProject` to resolve both the desired and actual projects to their canonical metadata. This allows safely comparing the resolved project IDs, preventing any false positive diffs due to ID vs number representations.
  3. We resolved the identity in `AdapterForObject` by utilizing the Resource-level `GetIdentity` method (`obj.GetIdentity(ctx, reader)`), which gracefully defaults to constructing the identity from the spec if `status.externalRef` is empty.
- **Impact**: Ensures that immutable service project attachments are reconciled seamlessly, handles project ID/number variations correctly without false diffs, and prevents creation failure for new resources.

### 2026-12-08 AppHubBoundary Prepopulation & Proto Overlay
- **Context**: Greenfield direct KRM types prepopulation for AppHubBoundary (GVK: `apphub.cnrm.cloud.google.com/v1alpha1`, Kind: `AppHubBoundary`, Issue #17317).
- **Problem**:
  1. `google.cloud.apphub.v1.Boundary` was published in newer `googleapis` versions than the pinned SHA in `apis/git.versions`.
  2. Additionally, `go.mod` and `mockgcp/go.mod` contained an obsolete `replace cloud.google.com/go/apphub => cloud.google.com/go/apphub v0.4.0` directive which hid `Boundary` in `apphubpb` despite `require cloud.google.com/go/apphub v1.4.1` already being present.
- **Solution**:
  1. Added proto overlay for `boundary.proto` and the corresponding RPCs (`GetBoundary`, `UpdateBoundary`) in `mockgcp/apis/google/cloud/apphub/v1/` and hooked up the copy overlay in `dev/tools/controllerbuilder/generate-proto.sh`.
  2. Removed the obsolete `replace` directive for `cloud.google.com/go/apphub` in `go.mod` and `mockgcp/go.mod`.
  3. Prepopulated `AppHubBoundary` using `controllerbuilder generate-types` and `generate-identity` in `apis/apphub/generate.sh`, added to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`, and recorded open entries in `apis/apphub/judgement_queue.yaml`.
  4. Marked new upstream proto fields added in `cloud.google.com/go/apphub v1.4.1` (such as `Application` properties/type, `ServiceProperties` functional type/identity/registration type/extended metadata, and `WorkloadProperties` equivalents) as `f.Unimplemented_NotYetTriaged` across AppHub fuzzers.
- **Impact**: Enables `AppHubBoundary` direct KRM types generation and subsequent judgement triage in Step 1b, while keeping existing AppHub roundtrip fuzzers green.

### 2026-12-08 AppHubBoundary Judgement Queue Triage & KRM Types Finalization
- **Context**: Greenfield direct KRM types finalization and judgement queue triage for AppHubBoundary (GVK: `apphub.cnrm.cloud.google.com/v1alpha1`, Kind: `AppHubBoundary`, Issue #17355).
- **Problem**:
  1. `judgement_queue.yaml` flagged `location-or-parent-ref` for `.spec.location`, noting `parent.ProjectAndLocationRef` could replace separate `projectRef` and `location`.
  2. `crm_node` was flagged as `possible-reference-by-description` with template `projects/{project-number}`. Leaving it as a plain string fails `TestMissingRefs`.
  3. `verify-resource-docs-link` was open due to no standalone `projects.locations.boundary` doc page existing (the REST method is `projects.locations/getBoundary`).
  4. Mapping `crmNodeRef` to proto `Boundary_CrmNode` failed standard generator compilation because `crm_node` is a `oneof scope` string field in protobuf, which requires custom mapping logic.
- **Solution**:
  1. Inlined `*parent.ProjectAndLocationRef` in `AppHubBoundarySpec`, replacing the separate `ProjectRef` and `Location` fields.
  2. Replaced `CrmNode *string` with `CrmNodeRef *refsv1beta1.ProjectRef` with tag `json:"crmNodeRef,omitempty"` and kept the `// +kcc:proto:field=google.cloud.apphub.v1.Boundary.crm_node` marker.
  3. Updated the resource documentation URL to `https://cloud.google.com/app-hub/docs/reference/rest/v1/projects.locations/getBoundary` and removed `// +kcc:guess=source-link`.
  4. Implemented `AppHubBoundarySpec_v1alpha1_FromProto` and `AppHubBoundarySpec_v1alpha1_ToProto` in `pkg/controller/direct/apphub/apphubboundary_mapper.go` to handle the `oneof scope` `*pb.Boundary_CrmNode` mapping for `CrmNodeRef`.
  5. Resolved all 4 open entries in `apis/apphub/judgement_queue.yaml` with `resolution: edited`.
- **Impact**: AppHubBoundary types and schema conform to KCC direct standards with proper reference and parent representations; all apichecks and unit tests pass.

### 2026-12-08 AppHubBoundary Greenfield Controller, Fuzzer, and E2E Fixtures Implementation
- **Context**: Greenfield direct controller, fuzzer, and E2E fixture implementation for AppHubBoundary (GVK: `apphub.cnrm.cloud.google.com/v1alpha1`, Kind: `AppHubBoundary`, Issue #17376).
- **Problem**:
  1. `AppHubBoundary` is a singleton per project and location (`global`). The GCP API only exposes `GetBoundary` and `UpdateBoundary` (returning an LRO) with no `CreateBoundary` or `DeleteBoundary` RPCs.
  2. Because there is no `DELETE` RPC on GCP for Boundary, the HTTP log lifecycle validator (`pkg/test/httplogreport`) flags a V4 failure (`MISSING DELETE RPC`) unless the kind is registered in `IsNonDeletable()`.
  3. When `crmNode` is omitted on `UpdateBoundary` without field mask, GCP clears the CRM node attachment. However, with standard `CompareGreenfieldSpec` and `mergeUnsetFieldsGreenfield`, unspecified KRM fields are preserved from actual state during reconciliation.
- **Solution**:
  1. Generated direct controller and fuzzer using one-shot `controllerbuilder generate-controller` and `generate-fuzzer` with `--prepopulate-resource`. The generator correctly modeled singleton update-as-create and removal of finalizers on deletion without deleting the GCP resource.
  2. Registered `AppHubBoundary` in `static_config.go` using `generate_static_config.py`.
  3. Added `"AppHubBoundary"` to `IsNonDeletable()` in `pkg/test/httplogreport/fixture/loader.go` and added test coverage in `loader_test.go`.
  4. Created minimal and maximal E2E fixtures targeting `location: global`. In `apphubboundary-maximal`, exercised in-place mutation of `.spec.crmNodeRef` between project number (`projects/${projectNumber}`) and project ID (`projects/${projectId}`), verifying `UpdateBoundary` and LRO wait logic with `updateMask: crmNode` against real GCP via `RECORD_AUDIT_PROBE=1 ./hack/record-gcp`, passing all 7/7 lifecycle validation checks.
- **Impact**: Direct reconciliation, round-trip fuzz testing, and golden lifecycle fixtures for AppHubBoundary are fully operational and validated against real GCP.

### 2026-12-12 AppHubWorkload Judgement Queue Triage & KRM Types Finalization
- **Context**: Greenfield direct KRM types finalization and judgement queue triage for AppHubWorkload (GVK: `apphub.cnrm.cloud.google.com/v1alpha1`, Kind: `AppHubWorkload`, Issue #17939).
- **Problem**:
  1. `judgement_queue.yaml` flagged `identity-root-unknown`, `parent-ref-not-modelled`, and `location-or-parent-ref` for AppHubWorkload, whose parent is `projects/{project}/locations/{location}/applications/{application}`.
  2. In `apis/apphub/v1beta1/apphubapplication_reference.go`, `ApplicationRef` only implemented `refsv1beta1.ExternalNormalizer` and lacked `refs.Ref` interface methods (`Normalize`, `GetExternal`, `SetExternal`, `GetNamespacedName`, `GetGVK`, `ValidateExternal`), preventing `controllerbuilder generate-identity` from resolving the parent reference identity cleanly.
  3. `.spec.discoveredWorkload` was flagged with `authoritative-proto-reference` pointing to `apphub.googleapis.com/DiscoveredWorkload`.
- **Solution**:
  1. Replaced `ProjectRef` and `Location` in `AppHubWorkloadSpec` with a required, immutable `ParentRef *apphubv1beta1.ApplicationRef` (`json:"parentRef"`).
  2. Implemented `refs.Ref` interface methods on `ApplicationRef` in `apis/apphub/v1beta1/apphubapplication_reference.go` delegating to `NormalizedExternal`, without changing the parent CRD schema.
  3. Converted `DiscoveredWorkload *string` to `DiscoveredWorkloadRef *DiscoveredWorkloadRef` with `json:"discoveredWorkloadRef"` and immutability validation.
  4. Regenerated identity via `controllerbuilder generate-identity`, which successfully resolved `spec.parentRef`.
  5. Regenerated controller, mapper, and fuzzer using `generate-controller` and `generate-fuzzer` to stay in lockstep.
  6. Resolved all 5 open entries for `AppHubWorkload` in `apis/apphub/judgement_queue.yaml` with `resolution: edited`.
- **Impact**: AppHubWorkload types and CRD follow single-parent and reference conventions, fuzzer roundtrips cleanly, and all apichecks tests pass.

### 2026-12-12 AppHubService Judgement Queue Triage & KRM Types Finalization
- **Context**: Greenfield direct KRM types finalization and judgement queue triage for AppHubService (GVK: `apphub.cnrm.cloud.google.com/v1alpha1`, Kind: `AppHubService`, Issue #17927).
- **Problem**:
  1. `AppHubService` is a child resource of `AppHubApplication` with URL pattern `projects/{project}/locations/{location}/applications/{application}/services/{service}`.
  2. `judgement_queue.yaml` flagged `identity-root-unknown`, `parent-ref-not-modelled`, and `location-or-parent-ref`. Spec had separate `ProjectRef` and `Location` instead of a single `spec.parentRef`.
  3. The parent resource `AppHubApplication` (`apphub.cnrm.cloud.google.com/v1beta1`) already has `ApplicationRef` in `apis/apphub/v1beta1/apphubapplication_reference.go`, but it lacked implementation of `refsv1beta1.Ref` methods (`GetGVK`, `GetNamespacedName`, `GetExternal`, `SetExternal`, `ValidateExternal`, `Normalize`) and registration with `refsv1beta1.Register`.
  4. `.spec.discoveredService` was flagged as `authoritative-proto-reference` (referencing `AppHubDiscoveredService`). Modeling it as a reference requires field name ending in `Ref` (`discoveredServiceRef`) with `json:"discoveredServiceRef,omitempty"` to pass `TestMissingRefs`.
  5. Changing `.spec.discoveredService` from a primitive string to a reference required custom mapper methods `AppHubServiceSpec_v1alpha1_FromProto` and `AppHubServiceSpec_v1alpha1_ToProto` to map between string in proto and `DiscoveredServiceRef.External`.
- **Solution**:
  1. Updated `ApplicationRef` in `apis/apphub/v1beta1/apphubapplication_reference.go` to implement `refsv1beta1.Ref` and registered it via `refsv1beta1.Register(&ApplicationRef{}, &AppHubApplication{})`.
  2. Replaced `ProjectRef` and `Location` in `AppHubServiceSpec` with required, immutable `spec.parentRef` (`*apphubv1beta1.ApplicationRef`).
  3. Modeled `DiscoveredService` on `AppHubServiceSpec` as `DiscoveredService *DiscoveredServiceRef` with JSON tag `discoveredServiceRef,omitempty`.
  4. Implemented `AppHubServiceSpec_v1alpha1_FromProto` and `AppHubServiceSpec_v1alpha1_ToProto` in `pkg/controller/direct/apphub/apphubservice_mapper.go`.
  5. Re-ran `./apis/apphub/generate.sh`, updating CRD and generating `apphubservice_identity.generated.go`.
  6. Added comprehensive unit tests in `apis/apphub/v1alpha1/apphubservice_identity_test.go` covering `FromExternal`, `ParentString`, `Host`, and `GetIdentity` (including `status.externalRef` drift checking).
  7. Resolved all 5 open entries for `AppHubService` in `apis/apphub/judgement_queue.yaml`.
- **Impact**: `AppHubService` types conform cleanly to KCC direct standards with single parentRef and DiscoveredService reference; all unit tests, linters, and apichecks pass.

### 2026-12-12 AppHubWorkload Greenfield Controller & E2E Fixtures
- **Context**: Greenfield direct controller implementation, fuzzer validation, and E2E fixtures for AppHubWorkload (GVK: `apphub.cnrm.cloud.google.com/v1alpha1`, Kind: `AppHubWorkload`, Issue #17988).
- **Problem**:
  1. Real GCP AppHub returns `discoveredWorkload` with the project number (e.g. `projects/<number>/locations/...`) even when the user specified project ID (`projects/<id>/locations/...`). Because `discovered_workload` is marked `IMMUTABLE` in proto, `CompareGreenfieldSpec` detected a diff on the immutable field and blocked updates with `error updating: change to immutable field discovered_workload`.
  2. GCP requires camelCase `discoveredWorkloads` in API requests (`projects/*/locations/*/discoveredWorkloads/*`), whereas `ParseDiscoveredWorkloadExternal` strictly required lowercase `tokens[4] == "discoveredworkloads"`.
- **Solution**:
  1. Updated `ParseDiscoveredWorkloadExternal` in `apis/apphub/v1alpha1/apphubdiscoveredworkload_identity.go` to use `!strings.EqualFold(tokens[4], "discoveredworkloads")` to accept canonical camelCase `discoveredWorkloads`.
  2. Added a `normalize` hook in `apphubworkload_controller.go` passed to `common.CompareGreenfieldSpec` that matches the discovered workload ID and location between desired and actual, adopting `a.actual.GetDiscoveredWorkload()` to prevent false diffs caused by project ID vs project number representation.
  3. Created minimal and maximal E2E fixtures in `pkg/test/resourcefixture/testdata/basic/apphub/v1alpha1/apphubworkload/` with prerequisite `AppHubApplication` dependencies, covering all mutable fields (`displayName`, `description`, `attributes.criticality`, `attributes.environment`, `attributes.businessOwners`, `attributes.developerOwners`, `attributes.operatorOwners`).
  4. Recorded authentic golden files against real GCP via `RECORD_AUDIT_PROBE=1 ./hack/record-gcp`, passing all 7/7 lifecycle checks and verifying re-reconciliation.
- **Impact**: AppHubWorkload direct controller and E2E fixtures are validated and functional against real GCP with clean round-trip fuzz testing and CRD test coverage.

### 2026-12-12 AppHubWorkload MockGCP Implementation and Alignment
- **Context**: Greenfield MockGCP implementation and golden log alignment for AppHubWorkload (GVK: `apphub.cnrm.cloud.google.com/v1alpha1`, Kind: `AppHubWorkload`, Issue #18033).
- **Problem**:
  1. `mockgcp` lacked mock support for `Workload` methods (`CreateWorkload`, `GetWorkload`, `UpdateWorkload`, `DeleteWorkload`, `ListWorkloads`) under `AppHubV1Service`.
  2. In real GCP, AppHub returns `discoveredWorkload` with the project number instead of project ID and populates `workloadProperties` and `workloadReference` based on the referenced discovered workload.
  3. `config/tests/samples/create/harness.go` skipped `AppHubWorkload` tests when run against MockGCP.
- **Solution**:
  1. Implemented full CRUD and LRO operations for `AppHubWorkload` in `mockgcp/mockapphub/workload.go`, verifying the parent application exists and returning standard 404 NOT_FOUND errors.
  2. Handled `discoveredWorkload` project number canonicalization (`projects/<projectNumber>/locations/...`) and populated default `workloadProperties` and `workloadReference` values matching real GCP behavior.
  3. Added `AppHubWorkload` to the MockGCP supported GroupKinds in `config/tests/samples/create/harness.go`.
  4. Verified both minimal and maximal fixtures via `./hack/compare-mock`, generated `_http_mock.log` files with zero behavioral discrepancy, and verified that `./dev/ci/presubmits/tests-e2e-fixtures-suite apphub` passes all tests.
- **Impact**: AppHubWorkload E2E fixtures can run hermetically in CI against MockGCP, verifying full lifecycle reconciliation and re-reconciliation behavior without requiring real GCP access.

### 2026-12-12 AppHubService Greenfield Controller, Fuzzer, and E2E Fixtures Implementation
- **Context**: Greenfield direct controller, fuzzer, and E2E fixtures implementation for AppHubService (GVK: `apphub.cnrm.cloud.google.com/v1alpha1`, Kind: `AppHubService`, Issue #18020).
- **Problem**:
  1. `ParseDiscoveredServiceExternal` in `apis/apphub/v1alpha1/apphubdiscoveredservice_identity.go` strictly checked `tokens[4] != "discoveredservices"`, causing parsing errors when external reference URIs use standard GCP camelCase `discoveredServices`.
  2. `AdapterForObject` in `pkg/controller/direct/apphub/apphubservice_controller.go` was missing `common.NormalizeGreenfieldReferences(ctx, reader, obj, nil)`, which normalizes referenced dependencies like `discoveredServiceRef`.
  3. Real GCP AppHub returns `registrationType` inside `serviceProperties` in API responses, but this field is not present in the pinned `googleapis` protobuf descriptor in `.build/googleapis.pb`. This caused the V7 authenticity check to flag an unknown field schema error during golden log validation.
- **Solution**:
  1. Updated `ParseDiscoveredServiceExternal` to use `!strings.EqualFold(tokens[4], "discoveredservices")` so both lowercase and camelCase path tokens are accepted.
  2. Added `common.NormalizeGreenfieldReferences(ctx, reader, obj, nil)` in `AdapterForObject`.
  3. Added `removePaths` for `.serviceProperties.registrationType` and `.response.serviceProperties.registrationType` in `tests/e2e/normalize.go` and `mockgcp/mockapphub/normalize.go`.
  4. Created minimal and maximal E2E fixtures targeting `location: us-central1` with an `AppHubApplication` parent dependency. Exercised full lifecycle (create, in-place update of all mutable attributes, re-reconciliation, and clean deletion) and recorded golden HTTP and audit probe logs against real GCP using `RECORD_AUDIT_PROBE=1 ./hack/record-gcp`, achieving 7/7 passing automated checks.
- **Impact**: AppHubService reconciles cleanly, supports external discovered service references in both camelCase and lowercase formats, and has authentic golden logs and audit probe verified against real GCP.

