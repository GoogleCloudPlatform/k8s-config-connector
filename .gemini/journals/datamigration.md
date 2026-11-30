# Database Migration Service Journal

### [2026-06-05] Datamigration (CloudDMS) DatabaseMigrationConversionWorkspace Greenfield Scaffolding
- **Context**: Greenfield types scaffolding for `DatabaseMigrationConversionWorkspace`.
- **Problem**: Running `generate-types` with `--service google.cloud.datamigration.v1` fails since the actual underlying Google API and protobuf package is named `google.cloud.clouddms.v1`, despite the service endpoint being `datamigration.googleapis.com`.
- **Solution**: Set `--service` parameter to `google.cloud.clouddms.v1` inside the `generate.sh` script, while keeping the group as `datamigration.cnrm.cloud.google.com` to achieve the target KRM API version and structure.
- **Impact**: Enables successful code generation and alignment for direct resources belonging to Database Migration Service (DMS).

### [2026-06-05] DatabaseMigrationMigrationJob Greenfield Types Implementation
- **Context**: Greenfield implementation of `DatabaseMigrationMigrationJob` type scaffolding, IdentityV2, and CRD generation under the new `datamigration` group (`datamigration.cnrm.cloud.google.com/v1alpha1`).
- **Problem**: The GCP service uses the host `datamigration.googleapis.com` but the proto package name is registered as `google.cloud.clouddms.v1`. When running the `controllerbuilder` generator tool, using `--service google.cloud.datamigration.v1` caused a "failed to find the proto message" error because the proto file structure in googleapis is defined under `clouddms`.
- **Solution**: Set `--service google.cloud.clouddms.v1` in the `generate.sh` CLI invocation, while keeping `--api-version datamigration.cnrm.cloud.google.com/v1alpha1` and resource name mappings matching the new `DatabaseMigrationMigrationJob`. This correctly aligned KCC's codegen to read from the compiled `clouddms` protobuf schemas while scaffolding types under the brand-new KCC `datamigration` API group.
- **Impact**: Enables next-generation `datamigration` resources to be successfully scaffolded using the `clouddms` protos without needing duplicate proto copies or experiencing generator lookup errors.

### [2026-06-05] Implement Direct Types and IdentityV2 for DatabaseMigrationPrivateConnection
- **Context**: Greenfield implementation of `DatabaseMigrationPrivateConnection` under `datamigration.cnrm.cloud.google.com/v1alpha1`.
- **Problem**: The proto service for `datamigration` is actually `google.cloud.clouddms.v1`. Specifying `google.cloud.datamigration.v1` in `generate-types` results in a message not found error.
- **Solution**: Set the `--service` flag to `google.cloud.clouddms.v1` while configuring `--api-version` to `datamigration.cnrm.cloud.google.com/v1alpha1`. This correctly pulls the `PrivateConnection` proto and compiles everything under the correct API group directory `apis/datamigration/v1alpha1/`.
- **Impact**: Helps next agents realize that DMS / Data Migration Service maps internally to `clouddms` protos in GCP googleapis.

### [2026-11-29] DataMigrationMappingRule Judgement Queue Triage and ParentRef
- **Context**: Triaging judgement queue and finalizing KRM types, identity, and references for `DataMigrationMappingRule`.
- **Details**: `DataMigrationMappingRule` is a child resource of `DatabaseMigrationConversionWorkspace` (proto pattern `projects/{project}/locations/{location}/conversionWorkspaces/{conversion_workspace}/mappingRules/{mapping_rule}`).
- **Resolution**:
  - Generated `DatabaseMigrationConversionWorkspaceRef` by adding `--resource DatabaseMigrationConversionWorkspace:ConversionWorkspace` to `generate-identity` in `apis/datamigration/generate.sh`.
  - Modeled `spec.parentRef` on `DataMigrationMappingRule` as an immutable `*DatabaseMigrationConversionWorkspaceRef` and removed `projectRef` and `location`.
  - Retained `DataMigrationMappingRule:MappingRule` under `--prepopulate-resource` in `generate.sh` to preserve `EmitRequired` and `+required` OpenAPI validations on nested structs.
### [2026-11-30] DatabaseMigrationPrivateConnection Direct Controller Implementation
- **Context**: Implementing Greenfield direct controller, fuzzer, and E2E fixtures for `DatabaseMigrationPrivateConnection`.
- **Client**: `cloud.google.com/go/clouddms/apiv1` does not provide a REST client (`NewDataMigrationRESTClient`); the service uses gRPC (`NewDataMigrationClient` with `m.config.GRPCClientOptions()`).
- **Immutability**: Cloud DMS API does not support `UpdatePrivateConnection`. Spec changes are rejected using `common.CompareGreenfieldSpec`, while no-op reconciles refresh status.
- **Reference Normalization**: `common.NormalizeGreenfieldReferences` is called before resolving identity with `obj.GetIdentity` in `AdapterForObject`.
- **Custom Mappers**: `VpcPeeringConfig` uses `VpcNameRef *computerefs.ComputeNetworkRef` instead of raw string `vpc_name`, and the KRM field name `VpcPeeringConfig` differs slightly in casing from the proto camelCase. Custom mappers are implemented in `databasemigrationprivateconnection_mapper.go` and `--skip-proto PrivateConnection,VpcPeeringConfig` was added to `generate-mapper` in `apis/datamigration/generate.sh`.
- **LRO Handling**: Uses standard `op.Wait(ctx)` for LROs in `Create` and `Delete`. Recorded real-GCP fixtures with `RECORD_AUDIT_PROBE=1` to generate authentic audit probe logs alongside `_http.log`.

### [2026-11-30] DataMigrationMappingRule Controller and E2E Fixtures
- **Context**: Greenfield implementation of direct controller, E2E fixtures, and fuzzer for `DataMigrationMappingRule` under `datamigration.cnrm.cloud.google.com/v1alpha1`.
- **GCP Service Behavior**:
  - `MappingRule` requires `state: ENABLED` when creating the resource; omitting `state` causes GCP to return 400 `InvalidArgument` (`ResourceState cannot be unspecified`).
  - In Cloud DMS API (`google.cloud.clouddms.v1.DataMigrationService`), there is no `UpdateMappingRule` RPC; mapping rules are immutable on GCP. The direct controller detects spec diffs and rejects updates while refreshing status on no-op re-reconciliation.
  - `DatabaseMigrationConversionWorkspace` is used as a dependency in `dependencies.yaml` under `us-central1`.
  - In `AdapterForObject`, ensured `common.NormalizeGreenfieldReferences` is called.

### [2026-11-30] DataMigrationMappingRule MockGCP and Alignment
- **Context**: Phase 3 implementation of MockGCP and alignment for `DataMigrationMappingRule` (`datamigration.cnrm.cloud.google.com/v1alpha1`).
- **GCP Service Behavior in MockGCP**:
  - `MappingRule` responses omit the `name` field in GCP responses; mock sets `Name = ""` on returned messages to match.
  - `CreateMappingRule` generates `revisionCreateTime` and `revisionId`, normalized respectively to placeholder timestamp and `revision-id-placeholder`.
  - Creating a mapping rule sets `hasUncommittedChanges: true` and updates `has_rules` on the parent `ConversionWorkspace`.
  - Real GCP `DeleteMappingRule` returns `codes.NotFound` with message `com.google.apps.framework.request.CanonicalCodeException: MappingRule (<name>) does not exist Code: NOT_FOUND`; MockGCP deletes the stored object and returns the same canonical error to align with real GCP behavior.
  - Registered `DataMigrationMappingRule` in `config/tests/samples/create/harness.go`.



