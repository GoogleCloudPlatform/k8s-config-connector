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


