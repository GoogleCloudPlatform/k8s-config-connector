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

