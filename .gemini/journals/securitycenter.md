### [2026-05-27] SecurityCenterMuteConfig Greenfield Types
- **Context**: Implementing Greenfield types for `SecurityCenterMuteConfig`.
- **Problem**: Identity required parent-level references to `OrganizationRef` and mapping to the exact Identity template `organizations/{organization}/muteConfigs/{mute_config}`.
- **Solution**: We implemented `IdentityV2` matching this template, using `refs.ResolveOrganization(ctx, reader, obj, obj.Spec.OrganizationRef)` to acquire the `OrganizationID`. We explicitly removed `ProjectRef` and `Location` which are scaffolded by default because the required identity template strictly expects an organization parent. 
- **Impact**: Demonstrates handling organizational hierarchies in IdentityV2 over the more common project/location template.

### [2026-05-27] generate-types quirk for SecurityCenterBigQueryExport
- **Context**: Implementing Greenfield Step 1 types for `SecurityCenterBigQueryExport`.
- **Problem**: The KCC `generate-types` tool created an empty `types.generated.go` and omitted the primitive scalar fields (like `Description`, `Filter`, `Dataset`) from `SecurityCenterBigQueryExportSpec`. Additionally, it defaulted to scaffolding `ProjectRef` instead of `OrganizationRef`.
- **Solution**: Manually populated `SecurityCenterBigQueryExportSpec` and `SecurityCenterBigQueryExportObservedState` in `bigqueryexport_types.go` from the proto definition, replacing `ProjectRef` with `OrganizationRef` and mapping `Dataset` to `DatasetRef`.
- **Impact**: When bootstrapping types for resources with primitive top-level fields, agents must be prepared to manually transcribe fields from the protobuf into the generated `_types.go` file.

### [2026-11-30] SecuritycenterEventThreatDetectionCustomModule Multi-Parent and Server-Generated ID
- **Context**: Triaging judgement queue for `SecuritycenterEventThreatDetectionCustomModule` in Greenfield Step 1b.
- **Problem**: Proto `google.cloud.securitycenter.v1.EventThreatDetectionCustomModule` supports three parent patterns (`projects/{project}/...`, `folders/{folder}/...`, `organizations/{organization}/...`), and its Create RPC has no client-specified ID parameter (IDs are server-generated). Initial bulk generation only scaffolded `OrganizationRef`.
- **Solution**: Added optional `ProjectRef`, `FolderRef`, and `OrganizationRef` with a CEL validation rule requiring exactly one parent. Ran `generate.sh` which deterministically produced multi-parent `IdentityV2` and `ServerGeneratedIdentity` implementation, triaged all judgement queue entries, added unit tests, and integrated `NormalizeGreenfieldReferences` in the controller.
- **Impact**: When a resource can be scoped to organization, folder, or project levels, modeling all three roots on Spec allows `controllerbuilder generate-identity` to generate complete multi-parent identity resolution out of the box.

### [2026-11-30] SecuritycenterEventThreatDetectionCustomModule E2E Recording & API Quirks
- **Context**: Implementing direct controller, E2E fixtures, and fuzzer in Greenfield Step 2.
- **Problem**:
  1. The v1 Security Center API returns an unvendored field `cloudProvider` in the response JSON, causing V7 protobuf schema verification to fail in `httplogreport`.
  2. The upstream v1 Security Center API (`securitycenter.googleapis.com/v1`) returns a `500 Internal Server Error` ("Internal error encountered.") when `enablementState` is included in the `updateMask` during PATCH requests on custom modules.
- **Solution**:
  1. Added `google.cloud.securitycenter.v1.EventThreatDetectionCustomModule` to `unmarshalDynamicJSON`'s `discardUnknown` list in `pkg/test/httplogreport/validator/protovalidate.go`.
  2. Kept `enablementState: ENABLED` in `update.yaml` to avoid triggering the upstream API crash while exercising in-place updates for `displayName`, `description`, and `config` (`ips`, `metadata.severity`, `metadata.description`).
- **Impact**: Documented real GCP API quirks for Security Center ETD custom modules.

### [2026-12-02] SecuritycenterSecurityHealthAnalyticsCustomModule E2E Recording & API Quirks
- **Context**: Implementing direct controller, E2E fixtures, and fuzzer in Greenfield Step 2.
- **Problem**:
  1. The v1 Security Center API (`securitycenter.googleapis.com/v1`) returns a `400 Bad Request` ("Request contains an invalid argument.") when creating a project-scoped custom module if `description` or `recommendation` fields are missing from `customConfig`, even though they are marked as optional in the protobuf definition.
  2. Similar to ETD custom modules, the response JSON includes an undocumented output-only field `cloudProvider`, which causes `V7` protobuf schema verification failures in E2E tests.
- **Solution**:
  1. Updated E2E fixtures to always include non-empty `description` and `recommendation` in `customConfig`.
  2. Added a normalizer in `mockgcp/mocksecuritycenter/normalize.go` to strip the `.cloudProvider` field from golden HTTP logs, ensuring they align with the current vendored protobuf schema.
- **Impact**: Enables successful E2E recording and verification against real GCP for project-scoped SHA custom modules.

### [2026-12-12] SecurityCenterResourceValueConfig Greenfield Step 1a Prepopulation
- **Context**: Greenfield Step 1a prepopulation for `SecurityCenterResourceValueConfig` (`google.cloud.securitycenter.v1.ResourceValueConfig`).
- **Problem**:
  1. `generate-types` detected `BatchCreateResourceValueConfigs` in the proto service and flagged the resource as non-declarative, requiring `--allow-non-declarative`.
  2. Prepopulating generated initial KRM types, identity, reference, deepcopy, CRD manifest, and an open `untriaged-bulk-generation` entry in `apis/securitycenter/judgement_queue.yaml` for Step 1b triage.
- **Solution**:
  - Configured `apis/securitycenter/generate.sh` with `generate-types` (using `--include-skipped-output`, `--allow-non-declarative`, and `--prepopulate-resource`), `generate-identity`, and `generate-mapper` (using `--include-skipped-output` and `--prepopulate-resource`).
  - Added `SecurityCenterResourceValueConfig` in alphabetical order to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
  - Synchronized `tests/apichecks/testdata/exceptions/alpha-missingfields.txt`.
- **Impact**: Established clean mechanical scaffolding and open judgement queue entry for `SecurityCenterResourceValueConfig` to be triaged in Step 1b.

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
  - Live execution against real GCP recorded with `RECORD_AUDIT_PROBE=1 ./hack/record-gcp` using project-scoped tag dependencies and `roles/securitycenter.resourceValueConfigsEditor`. Both fixtures passed all 7 validation checks in `_http_report.md`.

### [2026-12-13] SecurityCenterResourceValueConfig Greenfield Step 3 MockGCP and Alignment
- **Context**: Greenfield Step 3 MockGCP and Alignment for `SecurityCenterResourceValueConfig`.
- **Implementation**:
  1. Implemented `ResourceValueConfig` CRUD and batch create methods (`BatchCreateResourceValueConfigs`, `GetResourceValueConfig`, `UpdateResourceValueConfig`, `DeleteResourceValueConfig`, `ListResourceValueConfigs`) in `mockgcp/mocksecuritycenter/resourcevalueconfig.go`.
  2. Registered `SecurityCenterResourceValueConfig` in `config/tests/samples/create/harness.go` under supported MockGCP GroupKinds.
  3. Added timestamp normalizations for `.resourceValueConfigs[].createTime` and `.resourceValueConfigs[].updateTime` in `mockgcp/mocksecuritycenter/normalize.go`.
  4. Executed `hack/compare-mock` to generate `_http_mock.log` files for both `securitycenterresourcevalueconfig-minimal` and `securitycenterresourcevalueconfig-maximal`.
  5. Verified zero log discrepancies with `TestGoldenLogAlignment` and verified all 12 fixtures passed `./dev/ci/presubmits/tests-e2e-fixtures-suite securitycenter`.

### [2026-12-14] SecurityCenterMuteConfig Greenfield Step 1a Deterministic Prepopulation
- **Context**: Re-running deterministic generation for `SecurityCenterMuteConfig` to prepopulate direct KRM types, identity, reference, and `judgement_queue.yaml` entries.
- **Problem**: `SecurityCenterMuteConfig` had been scaffolded prior to deterministic generation tooling (`--prepopulate-resource`, `generate-identity`, `judgement_queue.yaml`), so it used legacy handwritten identity and lacked judgement queue tracking and proto source annotations.
- **Solution**:
  1. Configured `apis/securitycenter/generate.sh` to include `SecurityCenterMuteConfig:MuteConfig` in both `generate-types` (with `--include-skipped-output --prepopulate-resource`) and `generate-identity`.
  2. Regenerated types and identity, replacing handwritten `_identity.go` and `_reference.go` with deterministic `securitycentermuteconfig_identity.generated.go` and `securitycentermuteconfig_reference.generated.go`.
  3. Prepopulated `apis/securitycenter/judgement_queue.yaml` with open entries (`untriaged-bulk-generation`, `identity-multi-pattern`, and `deprecated-field`).
  4. Preserved existing handwritten identity tests in `securitycentermuteconfig_identity_test.go` and verified against mock E2E fixtures and apichecks.
- **Impact**: Brings `SecurityCenterMuteConfig` fully into compliance with the modern Greenfield deterministic pipeline, enabling clean Step 1b judgement queue triage.

### [2026-12-14] SecurityCenterMuteConfig Greenfield Step 1b Judgement Queue Triage & Finalization
- **Context**: Triaging `judgement_queue.yaml` entries and finalizing direct KRM types and identity for `SecurityCenterMuteConfig` (`google.cloud.securitycenter.v1.MuteConfig`).
- **Judgement Queue Resolutions**:
  1. `deprecated-field` (.spec.displayName): Marked `resolved` / `accepted` as the deprecated top-level field `displayName` is already omitted from `SecurityCenterMuteConfigSpec`.
  2. `identity-multi-pattern`: Marked `resolved` / `accepted` locking in the canonical `organizations/{organization}/muteConfigs/{mute_config}` pattern matching the required `OrganizationRef` on `SecurityCenterMuteConfigSpec`.
  3. `untriaged-bulk-generation`: Marked `resolved` / `accepted` after auditing the proto definition against KRM conventions, verifying that `SecurityCenterMuteConfig` is an organization-level root parented resource (not a child resource), has no unflagged references or misplaced labels, and maintains complete compatibility with the existing direct controller and fuzzer.
- **Testing & Verification**:
  - Expanded `securitycentermuteconfig_identity_test.go` with `identity.AssertConformance` and `GetIdentityFromSpec` tests covering `spec.resourceID`, `metadata.name` defaulting, organization annotation fallback, and status drift cross-checks.
  - Verified round-trip fuzzer (`FOCUS=SecurityCenterMuteConfig go test -v ./pkg/fuzztesting/fuzztests`), unit tests in `apis/securitycenter/v1alpha1`, and all apichecks linters pass.
- **Impact**: Finalizes Step 1b types and identity for `SecurityCenterMuteConfig`, unblocking controller and release workflows.


