### [2026-05-27] SecurityCenterMuteConfig Greenfield Types
- **Context**: Implementing Greenfield types for `SecurityCenterMuteConfig`.
- **Problem**: Identity required parent-level references to `OrganizationRef` and mapping to the exact GCP resource name format `organizations/{org}/muteConfigs/{id}`.
- **Solution**: Handcrafted types, CRD, and reference mappings adhering to Greenfield conventions and tested with `apis/securitycenter/v1alpha1` test suite.

### [2026-10-15] SecuritycenterEventThreatDetectionCustomModule Types
- **Context**: Greenfield Step 1b types for `SecuritycenterEventThreatDetectionCustomModule`.
- **Problem**: Multi-parent patterns supported (organization, folder, project).
- **Solution**: Modeled projectRef, folderRef, and organizationRef on Spec and generated multi-parent identity supporting all three scopes.

### [2026-10-20] SecuritycenterSecurityHealthAnalyticsCustomModule Types
- **Context**: Greenfield Step 1b types for `SecuritycenterSecurityHealthAnalyticsCustomModule`.
- **Problem**: Multi-parent patterns and ServerGeneratedIdentity semantics.
- **Solution**: Modeled projectRef, folderRef, and organizationRef on Spec with CEL validation, reworded spec.resourceID as acquire-only server-generated ID, and generated identity.

### [2026-11-05] SecuritycenterEventThreatDetectionCustomModule Controller
- **Context**: Greenfield Step 2 direct controller, fuzzer, and fixtures for `SecuritycenterEventThreatDetectionCustomModule`.
- **Problem**: Cloud Audit Log probes and E2E recording.
- **Solution**: Implemented direct controller with custom mapper and round-trip fuzzer, recorded E2E fixtures against real GCP.

### [2026-11-12] SecuritycenterSecurityHealthAnalyticsCustomModule Controller
- **Context**: Greenfield Step 2 direct controller, fuzzer, and fixtures for `SecuritycenterSecurityHealthAnalyticsCustomModule`.
- **Problem**: Cloud Audit Log probes and E2E recording.
- **Solution**: Implemented direct controller with custom mapper and round-trip fuzzer, recorded E2E fixtures against real GCP.

### [2026-12-12] SecurityCenterResourceValueConfig Greenfield Step 1b Types and Identity Finalization
- **Context**: Triaging judgement queue and finalizing KRM types and identity for `SecurityCenterResourceValueConfig`.
- **Problem**:
  1. `ResourceValueConfig` uses server-generated IDs assigned by the Security Command Center service upon creation (`BatchCreateResourceValueConfigs`). The initial `ResourceID` comment did not indicate that it is server-generated, so `generate-identity` treated it as client-assigned and did not implement `ServerGeneratedIdentity`.
  2. The parent pattern is strictly `organizations/{organization}/resourceValueConfigs/{resource_value_config}`, so it is an organization-level root parented resource (not a child resource of another GCP resource), correctly represented by `OrganizationRef`.
- **Solution**:
  1. Updated `ResourceID` comment in `apis/securitycenter/v1alpha1/securitycenterresourcevalueconfig_types.go` to explicitly document server-generated acquire-only semantics (`The SecurityCenterResourceValueConfig ID (which is server-generated). This field is acquire-only...`).
  2. Re-ran `apis/securitycenter/generate.sh`, which deterministically updated `SecurityCenterResourceValueConfigIdentity` to implement `identity.ServerGeneratedIdentity` and updated conformance tests with `ExpectServerGenerated: true`.
  3. Resolved `untriaged-bulk-generation` and `identity-server-generated-id` in `apis/securitycenter/judgement_queue.yaml`.
- **Impact**: Cleanly finalized KRM types and identity for `SecurityCenterResourceValueConfig` ready for Step 2 controller implementation.

### [2026-12-13] SecurityCenterResourceValueConfig Client-Specified Identity & TagsTagValueRef
- **Context**: Real GCP recording on PR #18011 revealed `BatchCreateResourceValueConfigs` requires client-specified `name` and rejects omitted `name` with `HTTP 400 Bad Request`, and GCP validates tag value existence returning `500` for placeholder strings.
- **Problem**:
  1. `SecurityCenterResourceValueConfig` had been modeled as `ServerGeneratedIdentity` with acquire-only `spec.resourceID`.
  2. `spec.tagValues` was modeled as `[]string`, preventing dynamic references to `TagsTagValue` resources created in test fixtures.
- **Solution**:
  1. Switched `spec.tagValues` to `[]tagsv1beta1.TagsTagValueRef` and implemented custom mappers `SecurityCenterResourceValueConfigSpec_TagValues_ToProto` and `SecurityCenterResourceValueConfigSpec_TagValues_FromProto`.
  2. Converted `SecurityCenterResourceValueConfigIdentity` to handwritten `IdentityV2` defaulting `ResourceValueConfig` from `spec.resourceID` or `metadata.name`, and removed `--resource SecurityCenterResourceValueConfig:ResourceValueConfig` from `generate-identity` in `apis/securitycenter/generate.sh`.
  3. Regenerated CRD and mappers, updated `apis/securitycenter/judgement_queue.yaml`, and synchronized `alpha-missingfields.txt`.
- **Impact**: Unblocks authentic real-GCP E2E recording with dependent `TagsTagValue` resources.

### [2026-12-13] SecurityCenterResourceValueConfig Greenfield Step 2 Controller, Fixtures, and Fuzzer
- **Context**: Greenfield Step 2 direct controller, fuzzer, and E2E fixtures for `SecurityCenterResourceValueConfig` under `securitycenter.cnrm.cloud.google.com/v1alpha1`.
- **Implementation**:
  1. Generated direct controller (`pkg/controller/direct/securitycenter/securitycenterresourcevalueconfig_controller.go`) and round-trip fuzzer (`pkg/controller/direct/securitycenter/securitycenterresourcevalueconfig_fuzzer.generated.go`) using `controllerbuilder`.
  2. Implemented `Create()` via GAPIC REST client calling `BatchCreateResourceValueConfigs`, setting `resource.Name = a.id.String()` with client-specified identity (`IdentityV2`).
  3. Added `common.NormalizeGreenfieldReferences(ctx, reader, obj, nil)` in `AdapterForObject()` to resolve `spec.tagValues` (`TagsTagValueRef`).
  4. Implemented `Export()` mapping `obj.Spec.OrganizationRef` and setting short KRM name `a.id.ResourceValueConfig`.
  5. Updated `pkg/controller/resourceconfig/static_config.go` with direct reconciler configuration via `python3 dev/tasks/generate_static_config.py`.
  6. Retained `SecurityCenterResourceValueConfig` in `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
  7. Created minimal and maximal test fixtures under `pkg/test/resourcefixture/testdata/basic/securitycenter/v1alpha1/securitycenterresourcevalueconfig/` with project-scoped `TagsTagKey` and `TagsTagValue` dependencies.
  8. Verified 200-seed round-trip fuzzer (`FOCUS=SecurityCenterResourceValueConfig go test -v ./pkg/fuzztesting/fuzztests -run TestFocusedMappers -tags=fuzztests`) and all repository linter and apichecks tests.
- **Real-GCP Execution**:
  - Live execution against real GCP recorded with `RECORD_AUDIT_PROBE=1 ./hack/record-gcp` using project-scoped tag dependencies and `roles/securitycenter.resourceValueConfigsEditor`.
