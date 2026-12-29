### [2026-09-19] Greenfield Implementation for OracleDatabaseExadbVMCluster
- **Context**: Implementing Greenfield direct KRM types, identity, and generate.sh for `OracleDatabaseExadbVMCluster` (under issue #13321).
- **Problem**: The generator produced a mapping for `google.type.TimeZone` field (`TimeZone`), but the corresponding `TimeZone_FromProto` and `TimeZone_ToProto` mapper functions were undefined because `TimeZone` is a common message-based type under `google.golang.org/genproto/googleapis/type/datetime`.
- **Solution**: Created a handwritten mapper file `custom_mappers.go` under `pkg/controller/direct/oracledatabase/` and implemented the mapping functions `TimeZone_FromProto` and `TimeZone_ToProto` using the `google.golang.org/genproto/googleapis/type/datetime` package.
- **Impact**: Unblocks compiling direct controllers that reference common message-based fields (like `google.type.TimeZone`) where standard scalar mapping is insufficient.

### [2026-09-23] Greenfield Implementation for OracleDatabaseAutonomousDatabase
- **Context**: Implementing Greenfield direct KRM types, IdentityV2, Reference, and CRD for `OracleDatabaseAutonomousDatabase` (under issue #10293).
- **Problem**: The GCP proto defines `EncryptionKey` which is reused in both spec (input) and output state (under `properties.encryptionKeyHistoryEntries[]` in observed state). If the spec's `EncryptionKey` uses `KmsKeyRef` to reference a KMS CryptoKey, the status fields will inherit this KCC reference type, failing the `TestNoRefsInStatus` validation test.
- **Solution**: Designed and implemented custom `EncryptionKeyObservedState` and `EncryptionKeyHistoryEntryObservedState` types in `_types.go` specifically for status/observedState. These types represent reference fields (like `kmsKey`) as plain string pointers, isolating reference logic from status representation.
- **Impact**: Ensures that status fields strictly contain plain-string values instead of unresolved KCC references, preventing validation and reconciliation feedback loops.

### [2026-12-26] Greenfield Prepopulation for OracleDatabaseExascaleDBStorageVault
- **Context**: Greenfield Step 1a prepopulation of direct KRM types, IdentityV2, and `judgement_queue.yaml` for `OracleDatabaseExascaleDBStorageVault` (proto `google.cloud.oracledatabase.v1.ExascaleDbStorageVault`).
- **Generation & Scripts**: Added `OracleDatabaseExascaleDBStorageVault:ExascaleDbStorageVault` to `generate-types` and `generate-identity` in `apis/oracledatabase/generate.sh`.
- **Release Bundle**: Added `OracleDatabaseExascaleDBStorageVault` in strict alphabetical order to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
- **Judgement Queue**: Generated open entries in `apis/oracledatabase/judgement_queue.yaml` with `reason: untriaged-bulk-generation` and identity/parent reference notes for Step 1b triage.
- **Tests & Exceptions**: Recorded missing field exceptions in `tests/apichecks/testdata/exceptions/alpha-missingfields.txt`. All unit tests and `apichecks` pass cleanly.

### [2026-12-26] Greenfield Prepopulation for OracleDatabaseODBDNSZone
- **Context**: Prepopulating Greenfield direct KRM types, IdentityV2, and `judgement_queue.yaml` for `OracleDatabaseODBDNSZone` (under issue #19859).
- **Problem**: `odb_dns_zone.proto` was added in googleapis commit `9c0bfc06db6841da058b88c7054153ac22fc2465`, which was newer than the pinned SHA `054c87e45c4683ea5430ab609cbd4a445c4c4c71` in `apis/oracledatabase/generate.sh`. In addition, Go client library `cloud.google.com/go/oracledatabase` needed to be updated from `v1.5.0` to `v1.10.0` to provide the protobuf structures (`pb.OdbDnsZone`) and newly exposed fields on `IdentityConnector`.
- **Solution**: Updated `PROTO_SHA` in `apis/oracledatabase/generate.sh` to `9c0bfc06db6841da058b88c7054153ac22fc2465`, upgraded `cloud.google.com/go/oracledatabase` to `v1.10.0` in `go.mod` and `mockgcp/go.mod`, added `OracleDatabaseODBDNSZone` to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`, and executed `generate.sh` to scaffold types, identity, references, and mappers.
- **Impact**: Cleanly scaffolds `OracleDatabaseODBDNSZone` with `untriaged-bulk-generation` marked open in `judgement_queue.yaml`, passing all apichecks and unit tests.

### [2026-12-26] Greenfield Types & Judgement Queue Triage for OracleDatabaseExascaleDBStorageVault
- **Context**: Triaging `apis/oracledatabase/judgement_queue.yaml` and finalizing direct KRM types, identity, and references for `OracleDatabaseExascaleDBStorageVault` (issue #19868).
- **Parent & Location**: `ExascaleDbStorageVault` is a regional project-parented resource (`projects/{project}/locations/{location}/exascaleDbStorageVaults/{id}`). Inlined `*parent.ProjectAndLocationRef` in `OracleDatabaseExascaleDBStorageVaultSpec` to replace separate `ProjectRef` and `Location` fields.
- **References**: Replaced string field `exadataInfrastructure` with `ExadataInfrastructureRef *OracleDatabaseCloudExadataInfrastructureRef` pointing to `oracledatabase.cnrm.cloud.google.com/CloudExadataInfrastructure`.
- **Labels**: Retained `labels map[string]string` in `OracleDatabaseExascaleDBStorageVaultSpec` per direct resource standards, ensuring full fidelity with proto and proper mapper generation.
- **Reference & Identity Generation**: Removed the forward-declared placeholder `OracleDatabaseExascaleDBStorageVaultRef` and its identity from `oracledatabase_references.go`, allowing `dev/tools/controllerbuilder generate-identity` to generate canonical `_reference.generated.go` and `_identity.generated.go` files and register `refs.Register(&OracleDatabaseExascaleDBStorageVaultRef{}, &OracleDatabaseExascaleDBStorageVault{})`.
- **Judgement Queue**: Marked all 3 entries (`untriaged-bulk-generation`, `exadataInfrastructure`, `location`) in `apis/oracledatabase/judgement_queue.yaml` as resolved with resolution `edited`.
- **Validation**: Re-recorded `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` and verified that all apichecks, identity conformance tests, and package tests pass.

### [2026-12-26] Greenfield Types Judgement for OracleDatabaseODBDNSZone
- **Context**: Triaging `apis/oracledatabase/judgement_queue.yaml` and finalizing direct KRM types, IdentityV2, and CRD for `OracleDatabaseODBDNSZone` (under issue #19878).
- **Hierarchy & Parent Reference**: `OracleDatabaseODBDNSZone` is a child resource of `OracleDatabaseODBNetwork` (`projects/{project}/locations/{location}/odbNetworks/{odb_network}/odbDnsZones/{odb_dns_zone}`). Replaced `projectRef` and `location` with a required, immutable `spec.parentRef` (`*OracleDatabaseODBNetworkRef`), which reuses the existing external reference type from `apis/oracledatabase/v1alpha1/oracledatabase_references.go`.
- **Labels & Docs**: Preserved `spec.labels` on `OracleDatabaseODBDNSZoneSpec` per greenfield direct resource conventions, removed unverified `resource-docs` link (leaving valid `service-docs`), and resolved all judgement queue entries for `OracleDatabaseODBDNSZone`.
- **Identity & Code Generation**: Re-ran `apis/oracledatabase/generate.sh` which deterministically generated the identity resolution logic using `spec.parentRef.Normalize(...)`. Updated `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` accordingly.

### [2026-12-26] Greenfield Mock-Only Implementation and Release for OracleDatabaseExascaleDBStorageVault
- **Context**: Implementing direct controller, round-trip fuzzer, MockGCP service, and mock-only E2E fixtures for `OracleDatabaseExascaleDBStorageVault` without real GCP, adding `cnrm.cloud.google.com/experimental=true` label to CRD, and releasing from `BLOCKED_KINDS` (issue #19880).
- **Controller & Fuzzer**: Generated direct controller and round-trip fuzzer via `controllerbuilder generate-controller` and `generate-fuzzer` using proto SHA `9c0bfc06db6841da058b88c7054153ac22fc2465`. Registered `OracleDatabaseExascaleDBStorageVault` with `k8s.ReconcilerTypeDirect` in `pkg/controller/resourceconfig/static_config.go`.
- **MockGCP**: Added `mockgcp/mockoracledatabase` with `OracleDatabaseServer` mock implementation for `ExascaleDbStorageVault` (CRUD with LRO), generated grpc-gateway handlers in `mockgcp/generated/google/cloud/oracledatabase/v1/`, registered the mock service in `mockgcp/register.go`, and enabled the Kind in `config/tests/samples/create/harness.go`.
- **Fixtures & Mutability**: ExascaleDbStorageVault supports mutable `labels` in update requests (fields like `displayName` and storage properties are immutable in GCP). Created minimal and maximal fixtures under `pkg/test/resourcefixture/testdata/basic/oracledatabase/v1alpha1/oracledatabaseexascaledbstoragevault/`.
- **CRD Experimental Stamping & Release**: Added `// +kubebuilder:metadata:labels="cnrm.cloud.google.com/experimental=true"` to `OracleDatabaseExascaleDBStorageVault`, regenerated CRDs with `generate-crds`, verified parent fields conformance (`*parent.ProjectAndLocationRef`), and removed `OracleDatabaseExascaleDBStorageVault` from `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.

### [2026-12-26] Greenfield Controller & MockGCP for OracleDatabaseODBDNSZone (Mock-Only)
- **Context**: Greenfield mock-only direct controller, round-trip fuzzer, MockGCP implementation, and release for `OracleDatabaseODBDNSZone` (under issue #19883).
- **Controller & Fuzzer**: Generated direct controller and round-trip fuzzer using `dev/tools/controllerbuilder generate-controller` and `generate-fuzzer` with `--prepopulate-resource`. Registered `OracleDatabaseODBDNSZone` in `pkg/controller/resourceconfig/static_config.go`.
- **MockGCP Implementation**: Added `mockoracledatabase` service with `GetOdbDnsZone`, `CreateOdbDnsZone`, `UpdateOdbDnsZone`, and `DeleteOdbDnsZone` methods supporting LROs and update masks. Registered service in `mockgcp/register.go` and `config/tests/samples/create/harness.go`. Generated grpc gateway stubs.
- **E2E Golden Testing**: Recorded mock-only golden files for minimal and maximal fixtures under `pkg/test/resourcefixture/testdata/basic/oracledatabase/v1alpha1/oracledatabaseodbdnszone/`. Zero real-GCP HTTP logs or audit probe logs were generated.
- **CRD & Release**: Stamped `cnrm.cloud.google.com/experimental=true` label on `OracleDatabaseODBDNSZone` CRD, verified parent field conventions (`spec.parentRef`), and removed `OracleDatabaseODBDNSZone` from `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.

### [2026-12-28] Greenfield Prepopulation for OracleDatabaseGoldengateDeployment
- **Context**: Prepopulating Greenfield direct KRM types, IdentityV2, and `judgement_queue.yaml` for `OracleDatabaseGoldengateDeployment` (proto `google.cloud.oracledatabase.v1.GoldengateDeployment` under issue #19935).
- **Generation & Scripts**: Added `OracleDatabaseGoldengateDeployment:GoldengateDeployment` to `generate-types` and `generate-identity` in `apis/oracledatabase/generate.sh`.
- **Release Bundle**: Added `OracleDatabaseGoldengateDeployment` in strict alphabetical order to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
- **Judgement Queue**: Generated open entries in `apis/oracledatabase/judgement_queue.yaml` with `reason: untriaged-bulk-generation` and field-level triage entries for Step 1b.
- **Tests & Exceptions**: Recorded missing field exceptions in `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` and sensitive field in `sensitive.txt`. All unit tests and `apichecks` pass cleanly.

### [2026-12-28] Greenfield Prepopulation for OracleDatabaseODBNetwork
- **Context**: Greenfield Step 1a prepopulation of direct KRM types, IdentityV2, and `judgement_queue.yaml` for `OracleDatabaseODBNetwork` (proto `google.cloud.oracledatabase.v1.OdbNetwork` under issue #19938).
- **Generation & Scripts**: Added `OracleDatabaseODBNetwork:OdbNetwork` to `generate-types` and `generate-identity` in `apis/oracledatabase/generate.sh`. Existing `OracleDatabaseODBNetworkRef` in `oracledatabase_references.go` was detected cleanly by `controllerbuilder generate-identity`, generating `_identity.generated.go` and `_identity_generated_test.go` conforming to canonical patterns.
- **Release Bundle**: Added `OracleDatabaseODBNetwork` in strict alphabetical order to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
- **Judgement Queue**: Generated open entries in `apis/oracledatabase/judgement_queue.yaml` with `reason: untriaged-bulk-generation` and field references (`location`, `network`, `networkAttachment`) for Step 1b triage.
- **Tests & Exceptions**: Recorded missing field exceptions in `tests/apichecks/testdata/exceptions/alpha-missingfields.txt`. All unit tests and `apichecks` pass cleanly.

### [2026-12-28] Greenfield Types & Judgement Queue Triage for OracleDatabaseCloudExadataInfrastructure
- **Context**: Triaging `apis/oracledatabase/judgement_queue.yaml` and finalizing direct KRM types, identity, controller, and fuzzer for `OracleDatabaseCloudExadataInfrastructure` (issue #19942).
- **Parent & Location**: `CloudExadataInfrastructure` is a regional project-parented resource (`projects/{project}/locations/{location}/cloudExadataInfrastructures/{id}`). Inlined `*parent.ProjectAndLocationRef` in `OracleDatabaseCloudExadataInfrastructureSpec` to replace separate `ProjectRef` and `Location` fields.
- **Labels**: Retained `labels map[string]string` in `OracleDatabaseCloudExadataInfrastructureSpec` per direct resource standards.
- **Controller & Fuzzer**: Regenerated direct controller and fuzzer with `dev/tools/controllerbuilder generate-controller` and `generate-fuzzer`. The regenerated controller cleanly handles updates with `CompareSpecifiedSpec` and field masks. Verified round-trip fuzzing passes with `FOCUS=OracleDatabaseCloudExadataInfrastructure`.
- **Judgement Queue**: Resolved `location-or-parent-ref` and `untriaged-bulk-generation` entries as `edited` in `apis/oracledatabase/judgement_queue.yaml`.
- **Validation**: All `apichecks`, identity conformance, and package tests pass cleanly.

### [2026-12-28] Greenfield Prepopulation for OracleDatabaseGoldengateConnection
- **Context**: Prepopulating Greenfield direct KRM types, IdentityV2, and `judgement_queue.yaml` for `OracleDatabaseGoldengateConnection` (under issue #19936).
- **Generation & Scripts**: Added `OracleDatabaseGoldengateConnection:GoldengateConnection` to `generate-types` and `generate-identity` in `apis/oracledatabase/generate.sh`. Pinned proto SHA `9c0bfc06db6841da058b88c7054153ac22fc2465` already contained `google/cloud/oracledatabase/v1/goldengate_connection.proto` and client library `cloud.google.com/go/oracledatabase` v1.9.0 already included `GoldengateConnection` proto structures.
- **Release Bundle**: Added `OracleDatabaseGoldengateConnection` in strict alphabetical order to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
- **Judgement Queue**: Generated open entries in `apis/oracledatabase/judgement_queue.yaml` with `reason: untriaged-bulk-generation` along with reference and sensitive field triage items for Step 1b.
- **Tests & Exceptions**: Recorded missing field and sensitive field exceptions in `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` and `sensitive.txt`. Verified that all unit tests and `apichecks` pass cleanly.

### [2026-12-28] Greenfield Types & Judgement Queue Triage for OracleDatabaseODBNetwork
- **Context**: Triaging `apis/oracledatabase/judgement_queue.yaml` and finalizing direct KRM types, identity, and references for `OracleDatabaseODBNetwork` (under issue #19973).
- **Parent & Location**: `OdbNetwork` is a regional project-parented resource (`projects/{project}/locations/{location}/odbNetworks/{odb_network}`). Replaced separate `projectRef` and `location` with inlined `*parent.ProjectAndLocationRef` in `OracleDatabaseODBNetworkSpec`.
- **References**:
  - Replaced proto string field `network` with `NetworkRef *computerefs.ComputeNetworkRef` in `OracleDatabaseODBNetworkSpec`.
  - Moved single-use nested struct `PSCInterfaceConfig` from `types.generated.go` to `oracledatabaseodbnetwork_types.go` and replaced `networkAttachment` with `NetworkAttachmentRef *computev1alpha1.ComputeNetworkAttachmentRef`.
- **Labels**: Preserved `labels map[string]string` in `OracleDatabaseODBNetworkSpec` per direct greenfield resource standards.
- **Identity & References**: Removed the placeholder `OracleDatabaseODBNetworkRef` and `OracleDatabaseODBNetworkIdentity` from `oracledatabase_references.go`, allowing `controllerbuilder generate-identity` to generate canonical `oracledatabaseodbnetwork_reference.generated.go` (registering `refs.Register(&OracleDatabaseODBNetworkRef{}, &OracleDatabaseODBNetwork{})`) and full `oracledatabaseodbnetwork_identity.generated.go` (asserting `_ identity.IdentityV2 = &OracleDatabaseODBNetworkIdentity{}`).
- **Judgement Queue**: Resolved all 4 entries (`untriaged-bulk-generation`, `location`, `network`, `networkAttachment`) with resolution `edited`.
- **Validation**: Executed `./apis/oracledatabase/generate.sh` to update CRDs and mappers cleanly. All unit tests and `apichecks` pass.

### [2026-12-28] Greenfield Types & Judgement Queue Triage for OracleDatabaseGoldengateConnection
- **Context**: Triaging `apis/oracledatabase/judgement_queue.yaml` and finalizing direct KRM types, identity, and references for `OracleDatabaseGoldengateConnection` (proto `google.cloud.oracledatabase.v1.GoldengateConnection` under issue #19981).
- **Parent & Location**: `GoldengateConnection` is a regional project-parented resource (`projects/{project}/locations/{location}/goldengateConnections/{id}`). Inlined `*parent.ProjectAndLocationRef` in `OracleDatabaseGoldengateConnectionSpec` to replace separate `ProjectRef` and `Location` fields.
- **Top-Level Labels**: Retained `spec.labels` on `OracleDatabaseGoldengateConnectionSpec` per greenfield direct resource standards.
- **References**:
  - Replaced `odbNetwork` and `odbSubnet` strings with `OdbNetworkRef *OracleDatabaseODBNetworkRef` and `OdbSubnetRef *OracleDatabaseODBSubnetRef`.
  - Converted `goldengateDeploymentID` to `GoldengateDeploymentRef *OracleDatabaseGoldengateDeploymentRef`.
  - Converted `gcpOracleDatabaseID` to `GcpOracleDatabaseRef *OracleDatabaseAutonomousDatabaseRef`.
  - Converted `googleCloudStorageIcebergStorage` fields `bucket` and `projectID` to `BucketRef *storagev1beta1.StorageBucketRef` and `ProjectRef *refsv1beta1.ProjectRef`.
  - Moved the 14 connection properties nested structs containing `PasswordSecretVersion` (and keystore/truststore/ssl secret version) fields into `oracledatabasegoldengateconnection_types.go`, converting all 28 SecretVersion fields to `*refsv1beta1.SecretManagerSecretVersionRef`.
- **Custom Mappers**: Implemented custom mapping functions in `pkg/controller/direct/oracledatabase/custom_mappers.go` for the 17 connection properties structs and Iceberg storage struct to cleanly handle reference conversions and protobuf `oneof` password/credential options without modifying shared generator tooling.
- **Judgement Queue**: Resolved all 106 entries for `OracleDatabaseGoldengateConnection` in `apis/oracledatabase/judgement_queue.yaml` (`untriaged-bulk-generation`, references, deferred sensitive password fields, and non-applicable third-party IDs/credentials).
- **Validation**: Updated `tests/apichecks/testdata/exceptions/alpha-missingfields.txt`. All unit tests and `apichecks` pass cleanly.

### [2026-12-28] Greenfield Types & Judgement Queue Triage for OracleDatabaseGoldengateDeployment
- **Context**: Triaging `apis/oracledatabase/judgement_queue.yaml` and finalizing direct KRM types, identity, and references for `OracleDatabaseGoldengateDeployment` (under issue #19963).
- **Parent & Location**: Inlined `*parent.ProjectAndLocationRef` in `OracleDatabaseGoldengateDeploymentSpec` per Greenfield direct resource standards, replacing individual `projectRef` and `location` fields.
- **References**: Converted `odbNetwork` to `OdbNetworkRef *OracleDatabaseODBNetworkRef` and `odbSubnet` to `OdbSubnetRef *OracleDatabaseODBSubnetRef`. Converted `oggData.adminPasswordSecretVersion` to `AdminPasswordSecretVersionRef *refsv1beta1.SecretManagerSecretVersionRef` by moving `GoldengateOggDeployment` into `oracledatabasegoldengatedeployment_types.go`.
- **Sensitive Fields**: Marked `properties.oggData.adminPassword` as `resolution: deferred` pending team-wide conventions on sensitive inputs in greenfield direct resources.
- **Labels**: Retained `labels map[string]string` on `OracleDatabaseGoldengateDeploymentSpec` per direct resource standards.
- **Oneof Mapping**: `GoldengateOggDeployment` has a proto oneof `deployment_password_options` covering `admin_password` and `admin_password_secret_version`. Implemented custom mapper `GoldengateOggDeployment_ToProto` in `pkg/controller/direct/oracledatabase/custom_mappers.go` to construct `DeploymentPasswordOptions` correctly from either `AdminPassword` or `AdminPasswordSecretVersionRef`.
- **Validation**: Re-recorded `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` for newly named reference fields. All unit tests, `apichecks`, and builds pass cleanly.

### [2026-12-28] Greenfield Controller & MockGCP for OracleDatabaseODBNetwork (Mock-Only)
- **Context**: Greenfield mock-only direct controller, round-trip fuzzer, MockGCP implementation, and release for `OracleDatabaseODBNetwork` (under issue #19990).
- **Controller & Fuzzer**: Generated direct controller and round-trip fuzzer using `dev/tools/controllerbuilder generate-controller` and `generate-fuzzer` with `--prepopulate-resource`. Registered `OracleDatabaseODBNetwork` in `pkg/controller/resourceconfig/static_config.go`.
- **MockGCP Implementation**: Extended `mockoracledatabase` service with `GetOdbNetwork`, `CreateOdbNetwork`, `UpdateOdbNetwork`, `DeleteOdbNetwork`, and `ListOdbNetworks` methods supporting LROs, state initialization, entitlement ID population, and handling both camelCase and snake_case updateMask field names. Registered `OracleDatabaseODBNetwork` in `config/tests/samples/create/harness.go`.
- **E2E Golden Testing**: Recorded mock-only golden files for minimal and maximal fixtures under `pkg/test/resourcefixture/testdata/basic/oracledatabase/v1alpha1/oracledatabaseodbnetwork/`. Zero real-GCP HTTP logs or audit probe logs were generated.
- **CRD & Release**: Stamped `cnrm.cloud.google.com/experimental=true` label on `OracleDatabaseODBNetwork` CRD, verified parent field conventions (`*parent.ProjectAndLocationRef`), and removed `OracleDatabaseODBNetwork` from `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.

### [2026-12-28] Greenfield Controller & MockGCP for OracleDatabaseGoldengateConnection (Mock-Only)
- **Context**: Greenfield mock-only direct controller, round-trip fuzzer, MockGCP implementation, and release for `OracleDatabaseGoldengateConnection` (under issue #20001).
- **Controller & Fuzzer**: Generated direct controller and round-trip fuzzer using `dev/tools/controllerbuilder generate-controller` and `generate-fuzzer` with `--prepopulate-resource`. Registered `OracleDatabaseGoldengateConnection` in `pkg/controller/resourceconfig/static_config.go` with `k8s.ReconcilerTypeDirect`.
- **MockGCP Implementation**: Extended `mockgcp/mockoracledatabase` with `GetGoldengateConnection`, `CreateGoldengateConnection`, `UpdateGoldengateConnection`, `DeleteGoldengateConnection`, and `ListGoldengateConnections` supporting LROs and update masks. Registered the resource in `config/tests/samples/create/harness.go`.
- **E2E Golden Testing**: Recorded mock-only golden files for minimal and maximal fixtures under `pkg/test/resourcefixture/testdata/basic/oracledatabase/v1alpha1/oracledatabasegoldengateconnection/`. Handled normalization of `status.observedState.properties.updateTime` in `tests/e2e/normalize.go`. Zero real-GCP HTTP logs or audit probe logs were generated.
- **CRD & Release**: Stamped `cnrm.cloud.google.com/experimental=true` label on `OracleDatabaseGoldengateConnection` CRD, regenerated CRDs via `./dev/tasks/generate-crds`, verified parent field conventions (`*parent.ProjectAndLocationRef`), and removed `OracleDatabaseGoldengateConnection` from `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.

### [2026-12-28] Greenfield Prepopulation for OracleDatabaseODBSubnet
- **Context**: Greenfield Step 1a prepopulation of direct KRM types, IdentityV2, and `judgement_queue.yaml` for `OracleDatabaseODBSubnet` (proto `google.cloud.oracledatabase.v1.OdbSubnet` under issue #20016).
- **Generation & Scripts**: Added `OracleDatabaseODBSubnet:OdbSubnet` to `generate-types` and `generate-identity` in `apis/oracledatabase/generate.sh`. Existing `OracleDatabaseODBSubnetRef` and `OracleDatabaseODBSubnetIdentity` in `oracledatabase_references.go` were detected by `controllerbuilder generate-identity`, generating `_identity.generated.go` and `_identity_generated_test.go` conforming to canonical patterns.
- **Release Bundle**: Added `OracleDatabaseODBSubnet` in strict alphabetical order to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
- **Judgement Queue**: Generated open entries in `apis/oracledatabase/judgement_queue.yaml` with `reason: untriaged-bulk-generation` and field references (`identity-root-unknown`, `location`, `odbNetworkRef`) for Step 1b triage.
- **Tests & Exceptions**: Recorded missing field exceptions in `tests/apichecks/testdata/exceptions/alpha-missingfields.txt`. All unit tests and `apichecks` pass cleanly.

### [2026-12-28] Prepopulate Greenfield Types & Identity for OracleDatabaseDatabaseConnection
- **Context**: Prepopulating direct KRM types, identity, reference, and `judgement_queue.yaml` entries for `OracleDatabaseDatabaseConnection` (under issue #20017).
- **Tooling**: Updated `apis/oracledatabase/generate.sh` to include `OracleDatabaseDatabaseConnection:DatabaseConnection` for both `generate-types` and `generate-identity` with `--prepopulate-resource`.
- **Blocked Kinds**: Added `OracleDatabaseDatabaseConnection` to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle` in strict alphabetical order.
- **Queue**: Judgement queue entries generated with status `open` and untriaged-bulk-generation preserved for Step 1b triage.

### [2026-12-28] Greenfield Controller & MockGCP for OracleDatabaseGoldengateDeployment (Mock-Only)
- **Context**: Greenfield mock-only direct controller, round-trip fuzzer, MockGCP implementation, and release for `OracleDatabaseGoldengateDeployment` (under issue #20003).
- **Controller & Fuzzer**: Generated direct controller and round-trip fuzzer using `controllerbuilder generate-controller` and `generate-fuzzer` with `--prepopulate-resource`. Registered `OracleDatabaseGoldengateDeployment` with `k8s.ReconcilerTypeDirect` in `pkg/controller/resourceconfig/static_config.go`. Verified 200-seed round-trip fuzzing passes with `FOCUS=OracleDatabaseGoldengateDeployment`.
- **MockGCP Implementation**: Added `mockoracledatabase` service handlers for `GoldengateDeployment` (`GetGoldengateDeployment`, `CreateGoldengateDeployment`, `UpdateGoldengateDeployment`, `DeleteGoldengateDeployment`, `ListGoldengateDeployments`) supporting LROs and label update masks. Added `.properties.updateTime` and `.properties.createTime` normalization in `mockgcp/mockoracledatabase/normalize.go` and `tests/e2e/normalize.go`. Enabled Kind in `config/tests/samples/create/harness.go`.
- **E2E Golden Testing**: Recorded mock-only golden files for minimal and maximal fixtures under `pkg/test/resourcefixture/testdata/basic/oracledatabase/v1alpha1/oracledatabasegoldengatedeployment/`, covering all 25 spec fields and removing all missing field entries from `tests/apichecks/testdata/exceptions/alpha-missingfields.txt`. Verified zero real-GCP HTTP logs or audit probe logs were generated.
- **CRD & Release**: Stamped `cnrm.cloud.google.com/experimental=true` label on `OracleDatabaseGoldengateDeployment` CRD, regenerated CRD manifests via `./dev/tasks/generate-crds`, verified parent field conventions (`*parent.ProjectAndLocationRef`), and removed `OracleDatabaseGoldengateDeployment` from `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.

### [2026-12-28] Greenfield Types Judgement for OracleDatabaseODBSubnet
- **Context**: Triaging `apis/oracledatabase/judgement_queue.yaml` and finalizing direct KRM types, IdentityV2, and CRD for `OracleDatabaseODBSubnet` (under issue #20028).
- **Hierarchy & Parent Reference**: `OracleDatabaseODBSubnet` is a child resource of `OracleDatabaseODBNetwork` (`projects/{project}/locations/{location}/odbNetworks/{odb_network}/odbSubnets/{odb_subnet}`). Replaced `projectRef`, `location`, and guessed `odbNetworkRef` with a single required, immutable `spec.parentRef` (`*OracleDatabaseODBNetworkRef`), which reuses the existing reference type `OracleDatabaseODBNetworkRef`.
- **Identity & References**: Removed placeholder `OracleDatabaseODBSubnetRef` and `OracleDatabaseODBSubnetIdentity` from `apis/oracledatabase/v1alpha1/oracledatabase_references.go` (and deleted the file since it was the last placeholder in it). Running `apis/oracledatabase/generate.sh` generated `oracledatabaseodbsubnet_reference.generated.go` (registering `refs.Register(&OracleDatabaseODBSubnetRef{}, &OracleDatabaseODBSubnet{})`) and generated canonical `oracledatabaseodbsubnet_identity.generated.go` with `getIdentityFromOracleDatabaseODBSubnetSpec` resolving `spec.parentRef`.
- **Labels & Docs**: Preserved `spec.labels` on `OracleDatabaseODBSubnetSpec` per greenfield direct resource conventions. Verified `resource-docs` link (`https://docs.cloud.google.com/oracle/database/docs/reference/rest/v1/projects.locations.odbNetworks.odbSubnets`).
- **Judgement Queue & Validation**: Resolved all 4 judgement queue entries for `OracleDatabaseODBSubnet`. Updated `tests/apichecks/testdata/exceptions/alpha-missingfields.txt`. All unit tests, `TestRegisteredTemplatesMatchCAI`, `TestVerifyLabelsTestCasesExist`, and `apichecks` pass cleanly.
### [2026-12-28] Greenfield Types & Judgement Queue Triage for OracleDatabaseCloudVMCluster
- **Context**: Triaged `apis/oracledatabase/judgement_queue.yaml` and finalized direct KRM types, identity, and references for `OracleDatabaseCloudVMCluster` (under issue #20027).
- **Parent & Location**: Inlined `*parent.ProjectAndLocationRef` in `OracleDatabaseCloudVMClusterSpec` per Greenfield direct resource standards, replacing separate `projectRef` and `location` fields.
- **References**: Converted string fields with authoritative proto references into typed references:
  - `exadataInfrastructure` -> `ExadataInfrastructureRef *OracleDatabaseCloudExadataInfrastructureRef` (required)
  - `network` -> `NetworkRef *computerefs.ComputeNetworkRef`
  - `odbNetwork` -> `OdbNetworkRef *OracleDatabaseODBNetworkRef`
  - `odbSubnet` -> `OdbSubnetRef *OracleDatabaseODBSubnetRef`
  - `backupOdbSubnet` -> `BackupOdbSubnetRef *OracleDatabaseODBSubnetRef`
  - `odbDNSZone` -> `OdbDNSZoneRef *OracleDatabaseODBDNSZoneRef`
  - `exascaleDbStorageVault` -> `ExascaleDbStorageVaultRef *OracleDatabaseExascaleDBStorageVaultRef`
- **Labels**: Retained `labels map[string]string` on `OracleDatabaseCloudVMClusterSpec` per direct resource standards.
- **Code Generation & Testing**: Regenerated mappers, deepcopy code, and CRDs via `./apis/oracledatabase/generate.sh`. Verified round-trip focused fuzzer (`FOCUS=OracleDatabaseCloudVMCluster go test ./pkg/fuzztesting/fuzztests`), unit tests, and `apichecks` pass cleanly after updating `tests/apichecks/testdata/exceptions/alpha-missingfields.txt`.

### [2026-12-28] Greenfield Types & Judgement Queue Triage for OracleDatabaseDatabaseConnection
- **Context**: Triaging `apis/oracledatabase/judgement_queue.yaml` and finalizing direct KRM types, identity, and references for `OracleDatabaseDatabaseConnection` (proto `google.cloud.oracledatabase.v1.DatabaseConnection` under issue #20038).
- **Parent & Location**: `DatabaseConnection` is a regional project-parented resource (`projects/{project}/locations/{location}/databaseConnections/{id}`). Inlined `*parent.ProjectAndLocationRef` in `OracleDatabaseDatabaseConnectionSpec` to replace separate `ProjectRef` and `Location` fields.
- **Top-Level Labels**: Preserved `labels map[string]string` in `OracleDatabaseDatabaseConnectionSpec` per greenfield direct resource conventions.
- **References**:
  - Replaced proto string field `odbNetwork` with `OdbNetworkRef *OracleDatabaseODBNetworkRef`.
  - Replaced proto string fields `walletSecretVersion` and `passwordSecretVersion` with `WalletSecretVersionRef *refsv1beta1.SecretManagerSecretVersionRef` and `PasswordSecretVersionRef *refsv1beta1.SecretManagerSecretVersionRef`.
- **Oneof Mapping**: `wallet_secret_version` and `odb_network` are part of protobuf oneofs (`wallet_source` and `network_configuration`). Added `OracleDatabaseDatabaseConnectionSpec_ToProto` in `pkg/controller/direct/oracledatabase/custom_mappers.go` to cleanly map the references into oneof wrappers.
- **Documentation & Identity**: Verified identity URL format against proto pattern, resolved `identity-not-in-cai`, and removed unverified `resource-docs` link.
- **Judgement Queue**: Resolved all 7 entries for `OracleDatabaseDatabaseConnection` in `apis/oracledatabase/judgement_queue.yaml`.
- **Validation**: Re-recorded `tests/apichecks/testdata/exceptions/alpha-missingfields.txt`. All unit tests, `apichecks`, and builds pass cleanly.

### [2026-12-29] Greenfield Controller & MockGCP for OracleDatabaseODBSubnet (Mock-Only)
- **Context**: Greenfield mock-only direct controller, round-trip fuzzer, MockGCP implementation, and release for `OracleDatabaseODBSubnet` (under issue #20052).
- **Controller & Fuzzer**: Generated direct controller and round-trip fuzzer using `dev/tools/controllerbuilder generate-controller` and `generate-fuzzer` with `--prepopulate-resource`. Registered `OracleDatabaseODBSubnet` in `pkg/controller/resourceconfig/static_config.go` with `k8s.ReconcilerTypeDirect`.
- **MockGCP Implementation**: Extended `mockgcp/mockoracledatabase` with `GetOdbSubnet`, `CreateOdbSubnet`, `UpdateOdbSubnet`, `DeleteOdbSubnet`, and `ListOdbSubnets` supporting LROs and label update masks. Added `odbSubnetName`, `parseOdbSubnetName`, and `parseOdbSubnetParent` in `mockgcp/mockoracledatabase/names.go`. Registered `OracleDatabaseODBSubnet` in `config/tests/samples/create/harness.go`.
- **E2E Golden Testing**: Recorded mock-only golden files for minimal and maximal fixtures under `pkg/test/resourcefixture/testdata/basic/oracledatabase/v1alpha1/oracledatabaseodbsubnet/` using parent dependency `OracleDatabaseODBNetwork`. Removed `OracleDatabaseODBSubnet` entries from `tests/apichecks/testdata/exceptions/alpha-missingfields.txt`. Zero real-GCP HTTP logs or audit probe logs were generated.
- **CRD & Release**: Stamped `cnrm.cloud.google.com/experimental=true` label on `OracleDatabaseODBSubnet` CRD, regenerated CRDs via `./dev/tasks/generate-crds`, verified parent field conventions (single hierarchy field `spec.parentRef`), and removed `OracleDatabaseODBSubnet` from `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.

### [2026-12-29] Greenfield Direct Controller, MockGCP, and Release for OracleDatabaseDatabaseConnection (Mock-Only)
- **Context**: Implementing direct controller, round-trip fuzzer, MockGCP service, and mock-only E2E fixtures for `OracleDatabaseDatabaseConnection` without real GCP, adding `cnrm.cloud.google.com/experimental=true` label to CRD, and releasing from `BLOCKED_KINDS` (issue #20063).
- **Controller & Fuzzer**: Generated direct controller and round-trip fuzzer via `controllerbuilder generate-controller` and `generate-fuzzer` with `--prepopulate-resource`. Registered `OracleDatabaseDatabaseConnection` with `k8s.ReconcilerTypeDirect` in `pkg/controller/resourceconfig/static_config.go`.
- **MockGCP**: Implemented `GetDatabaseConnection`, `CreateDatabaseConnection`, `UpdateDatabaseConnection`, `DeleteDatabaseConnection`, and `ListDatabaseConnections` with LRO operations and updateMask support (handling both camelCase and snake_case paths) in `mockgcp/mockoracledatabase/databaseconnection.go`. Added name parser in `names.go`, timestamps normalization in `normalize.go`, and registered GroupKind in `config/tests/samples/create/harness.go`.
- **Fixtures & Testing**: Created minimal and maximal fixtures under `pkg/test/resourcefixture/testdata/basic/oracledatabase/v1alpha1/oracledatabasedatabaseconnection/`. Tested `labels` update in minimal and `labels` + `passwordSecretVersionRef` update in maximal, resolving secret references via `dependencies.yaml`. Recorded mock golden files (`_http_mock.log` and `_generated_object_*.golden.yaml`) with zero real-GCP logs or audit probes.
- **CRD Experimental Label & Release**: Added `// +kubebuilder:metadata:labels="cnrm.cloud.google.com/experimental=true"` on `OracleDatabaseDatabaseConnection`, regenerated CRDs with `generate-crds`, verified parent fields (`*parent.ProjectAndLocationRef`), removed `OracleDatabaseDatabaseConnection` from `alpha-missingfields.txt` and `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.

### [2026-12-29] Greenfield Controller & MockGCP for OracleDatabaseCloudVMCluster (Mock-Only)
- **Context**: Greenfield mock-only direct controller, round-trip fuzzer, MockGCP implementation, and release for `OracleDatabaseCloudVMCluster` (under issue #20061).
- **Controller & Fuzzer**: Verified direct controller and round-trip fuzzer under `pkg/controller/direct/oracledatabase/`. Updated controller `AdapterForObject` to call `common.NormalizeGreenfieldReferences` and `Update` to use `common.CompareSpecifiedSpec` with `diffRes.FieldMask` and `diffRes.MergedDesired`.
- **MockGCP Implementation**: Added MockGCP support for `CloudVmCluster` (`GetCloudVmCluster`, `CreateCloudVmCluster`, `UpdateCloudVmCluster`, `DeleteCloudVmCluster`, `ListCloudVmClusters`) with LROs and update mask handling in `mockgcp/mockoracledatabase/cloudvmcluster.go`. Registered `OracleDatabaseCloudVMCluster` in `config/tests/samples/create/harness.go`.
- **E2E Golden Testing**: Recorded mock-only golden files for minimal and maximal fixtures under `pkg/test/resourcefixture/testdata/basic/oracledatabase/v1alpha1/oracledatabasecloudvmcluster/`. In maximal fixtures, used external refs for `odbSubnetRef` and `backupOdbSubnetRef` to test full field coverage without dependency on unreleased child subnet controller. Zero real-GCP HTTP logs or audit probe logs were generated.
- **CRD & Release**: Stamped `cnrm.cloud.google.com/experimental=true` label on `OracleDatabaseCloudVMCluster` CRD, regenerated CRDs via `./dev/tasks/generate-crds`, verified parent field conventions (`*parent.ProjectAndLocationRef`), and removed `OracleDatabaseCloudVMCluster` from `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.

### [2026-12-29] Greenfield Prepopulation for OracleDatabaseGoldengateConnectionAssignment
- **Context**: Prepopulating Greenfield direct KRM types, IdentityV2, and `judgement_queue.yaml` for `OracleDatabaseGoldengateConnectionAssignment` (proto `google.cloud.oracledatabase.v1.GoldengateConnectionAssignment` under issue #20080).
- **Generation & Scripts**: Added `OracleDatabaseGoldengateConnectionAssignment:GoldengateConnectionAssignment` to `generate-types` and `generate-identity` in `apis/oracledatabase/generate.sh`. Pinned proto SHA `9c0bfc06db6841da058b88c7054153ac22fc2465` already contained `GoldengateConnectionAssignment` and Go client library already included proto structures.
- **Release Bundle**: Added `OracleDatabaseGoldengateConnectionAssignment` in strict alphabetical order to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
- **Judgement Queue**: Generated open entries in `apis/oracledatabase/judgement_queue.yaml` with `reason: untriaged-bulk-generation` and field references (`location`, `goldengateConnection`, `goldengateDeployment`) for Step 1b triage.
- **Tests & Exceptions**: Recorded missing field exceptions in `tests/apichecks/testdata/exceptions/alpha-missingfields.txt`. All unit tests and `apichecks` pass cleanly.

### [2026-12-29] Greenfield Prepopulation for OracleDatabaseDBSystem
- **Context**: Greenfield Step 1a prepopulation of direct KRM types, IdentityV2, and `judgement_queue.yaml` for `OracleDatabaseDBSystem` (proto `google.cloud.oracledatabase.v1.DbSystem` under issue #20081).
- **Generation & Scripts**: Added `OracleDatabaseDBSystem:DbSystem` to `generate-types` and `generate-identity` in `apis/oracledatabase/generate.sh`. Running `generate.sh` deterministically produced `oracledatabasedbsystem_types.go`, `oracledatabasedbsystem_identity.generated.go`, `oracledatabasedbsystem_identity_generated_test.go`, `oracledatabasedbsystem_reference.generated.go`, updated `types.generated.go`, `zz_generated.deepcopy.go`, `mapper.generated.go`, and the CRD manifest.
- **Release Bundle**: Added `OracleDatabaseDBSystem` in strict alphabetical order to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
- **Judgement Queue**: Appended open entries to `apis/oracledatabase/judgement_queue.yaml` with `reason: untriaged-bulk-generation` and field references (`location`, `odbNetwork`, `odbSubnet`, database credentials, and secret versions) for Step 1b triage.
- **Tests & Exceptions**: Recorded missing field exceptions in `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` and sensitive fields in `sensitive.txt`. All unit tests and `apichecks` pass cleanly.

### [2026-12-29] Greenfield Mock-Only Implementation and Release for OracleDatabaseExadbVMCluster
- **Context**: Greenfield mock-only direct controller, round-trip fuzzer, MockGCP implementation, and release for `OracleDatabaseExadbVMCluster` (under issue #20070).
- **Controller & Fuzzer**: Generated direct controller and round-trip fuzzer using `dev/tools/controllerbuilder generate-controller` and `generate-fuzzer` with `--prepopulate-resource`. Configured `common.WithFineGrained()` in `CompareSpecifiedSpec` so that updates produce `properties.node_count` in field mask rather than top-level `properties`. Registered `OracleDatabaseExadbVMCluster` in `pkg/controller/resourceconfig/static_config.go`.
- **MockGCP Implementation**: Added `exadbvmcluster.go` in `mockoracledatabase` with `GetExadbVmCluster`, `CreateExadbVmCluster`, `UpdateExadbVmCluster`, `DeleteExadbVmCluster`, and `ListExadbVmClusters` methods supporting LROs and update masks (handling both snake_case and camelCase field mask paths). Enabled the Kind in `config/tests/samples/create/harness.go`.
- **Fixtures & Mutability**: Created minimal and maximal fixtures under `pkg/test/resourcefixture/testdata/basic/oracledatabase/v1alpha1/oracledatabaseexadbvmcluster/` with `OracleDatabaseExascaleDBStorageVault` in `dependencies.yaml`, covering all spec fields and clearing all 24 missing field exceptions from `tests/apichecks/testdata/exceptions/alpha-missingfields.txt`. Recorded mock-only golden files (`_http_mock.log`, `_generated_object_*.golden.yaml`, `_identities.yaml`) with zero real-GCP HTTP or audit logs.
- **CRD & Release**: Stamped `cnrm.cloud.google.com/experimental=true` label on `OracleDatabaseExadbVMCluster` CRD, regenerated CRD manifests via `./dev/tasks/generate-crds`, verified parent field conventions (`spec.projectRef` + `spec.location`), and verified release status.

### [2026-12-29] Greenfield Types & Judgement Queue Triage for OracleDatabaseGoldengateConnectionAssignment
- **Context**: Triaging `apis/oracledatabase/judgement_queue.yaml` and finalizing direct KRM types, identity, and references for `OracleDatabaseGoldengateConnectionAssignment` (proto `google.cloud.oracledatabase.v1.GoldengateConnectionAssignment` under issue #20093).
- **Parent & Location**: `GoldengateConnectionAssignment` is a regional project-parented resource (`projects/{project}/locations/{location}/goldengateConnectionAssignments/{id}`). Inlined `*parent.ProjectAndLocationRef` in `OracleDatabaseGoldengateConnectionAssignmentSpec` to replace separate `ProjectRef` and `Location` fields.
- **Top-Level Labels**: Retained `spec.labels` on `OracleDatabaseGoldengateConnectionAssignmentSpec` per greenfield direct resource standards.
- **References**:
  - Moved single-use `GoldengateConnectionAssignmentProperties` struct from `types.generated.go` to `oracledatabasegoldengateconnectionassignment_types.go`.
  - Converted proto string field `goldengateConnection` to `GoldengateConnectionRef *OracleDatabaseGoldengateConnectionRef`.
  - Converted proto string field `goldengateDeployment` to `GoldengateDeploymentRef *OracleDatabaseGoldengateDeploymentRef`.
- **Code Generation & Mappers**: Regenerated code via `./apis/oracledatabase/generate.sh`. `mapper.generated.go` automatically generated `GoldengateConnectionRef` and `GoldengateDeploymentRef` mappings.
- **Judgement Queue**: Resolved all 4 entries for `OracleDatabaseGoldengateConnectionAssignment` in `apis/oracledatabase/judgement_queue.yaml` (`untriaged-bulk-generation`, `location-or-parent-ref`, and the two `authoritative-proto-reference` entries).
- **Validation**: Updated `tests/apichecks/testdata/exceptions/alpha-missingfields.txt`. All unit tests, `TestRegisteredTemplatesMatchCAI`, `TestVerifyLabelsTestCasesExist`, and `apichecks` pass cleanly.

### [2026-12-29] Greenfield Types & Judgement Queue Triage for OracleDatabaseDBSystem
- **Context**: Triaging `apis/oracledatabase/judgement_queue.yaml` and finalizing direct KRM types, identity, and references for `OracleDatabaseDBSystem` (proto `google.cloud.oracledatabase.v1.DbSystem` under issue #20095).
- **Parent & Location**: `DbSystem` is a regional project-parented resource (`projects/{project}/locations/{location}/dbSystems/{id}`). Inlined `*parent.ProjectAndLocationRef` in `OracleDatabaseDBSystemSpec`, replacing separate `ProjectRef` and `Location` fields.
- **Top-Level Labels**: Retained `spec.labels` on `OracleDatabaseDBSystemSpec` per greenfield direct resource conventions.
- **References**:
  - Replaced `odbNetwork` and `odbSubnet` strings with `OdbNetworkRef *OracleDatabaseODBNetworkRef` and `OdbSubnetRef *OracleDatabaseODBSubnetRef`.
  - Moved single-use nested structs `Database`, `DbHome`, and `DbSystemProperties` to `oracledatabasedbsystem_types.go` from `types.generated.go`.
  - Converted `adminPasswordSecretVersion` and `tdeWalletPasswordSecretVersion` to `*refsv1beta1.SecretManagerSecretVersionRef` (`AdminPasswordSecretVersionRef` and `TdeWalletPasswordSecretVersionRef`).
  - Added deferred exception in `refs_deferred.txt` for `.spec.properties.dbHome.database.name` because `OracleDatabaseDatabase` has no KCC resource or Ref type yet.
- **Judgement Queue**: Marked all 11 entries for `OracleDatabaseDBSystem` as resolved (`status: resolved`, with appropriate `edited`, `deferred`, or `not-applicable` resolutions).
- **Validation**: Regenerated CRD and mapper artifacts via `./apis/oracledatabase/generate.sh`. Updated missing field golden exceptions via `WRITE_GOLDEN_OUTPUT=1 go test ./tests/apichecks/... -run TestCRDFieldPresenceInTestsForAlpha`. All unit tests, `apichecks`, and package tests pass cleanly.

### [2026-12-29] Greenfield Mock-Only Implementation and Release for OracleDatabaseGoldengateConnectionAssignment
- **Context**: Greenfield mock-only direct controller, round-trip fuzzer, MockGCP implementation, and release for `OracleDatabaseGoldengateConnectionAssignment` (under issue #20097).
- **Controller & Fuzzer**: Generated direct controller and round-trip fuzzer using `dev/tools/controllerbuilder generate-controller` and `generate-fuzzer` with `--prepopulate-resource`. Registered `OracleDatabaseGoldengateConnectionAssignment` in `pkg/controller/resourceconfig/static_config.go`. Verified 200-seed round-trip fuzzing passes with `FOCUS=OracleDatabaseGoldengateConnectionAssignment`.
- **MockGCP Implementation**: Added `goldengateconnectionassignment.go` in `mockgcp/mockoracledatabase` with `GetGoldengateConnectionAssignment`, `CreateGoldengateConnectionAssignment`, `UpdateGoldengateConnectionAssignment`, `DeleteGoldengateConnectionAssignment`, and `ListGoldengateConnectionAssignments` methods supporting LROs and update masks. Registered the Kind in `config/tests/samples/create/harness.go`.
- **Fixtures & Mutability**: Created minimal and maximal fixtures under `pkg/test/resourcefixture/testdata/basic/oracledatabase/v1alpha1/oracledatabasegoldengateconnectionassignment/` with `OracleDatabaseGoldengateConnection` and `OracleDatabaseGoldengateDeployment` in `dependencies.yaml`, covering all spec fields and clearing all 6 missing field exceptions from `tests/apichecks/testdata/exceptions/alpha-missingfields.txt`. Recorded mock-only golden files (`_http_mock.log`, `_generated_object_*.golden.yaml`, `_identities.yaml`) with zero real-GCP HTTP or audit logs.
- **CRD & Release**: Stamped `cnrm.cloud.google.com/experimental=true` label on `OracleDatabaseGoldengateConnectionAssignment` CRD, regenerated CRD manifests via `./dev/tasks/generate-crds`, verified parent field conventions (`spec.projectRef` + `spec.location`), and removed `OracleDatabaseGoldengateConnectionAssignment` from `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.

### [2026-12-29] Greenfield Mock-Only Implementation and Release for OracleDatabaseDBSystem
- **Context**: Greenfield mock-only direct controller, round-trip fuzzer, MockGCP implementation, and release for `OracleDatabaseDBSystem` (under issue #20099).
- **Controller & Fuzzer**: Generated direct controller and round-trip fuzzer using `dev/tools/controllerbuilder generate-controller` and `generate-fuzzer` with `--prepopulate-resource`. Registered `OracleDatabaseDBSystem` in `pkg/controller/resourceconfig/static_config.go`.
- **MockGCP Implementation**: Added `dbsystem.go` in `mockoracledatabase` with `GetDbSystem`, `CreateDbSystem`, `UpdateDbSystem`, `DeleteDbSystem`, and `ListDbSystems` methods supporting LROs and update masks (handling labels replacement and individual label paths). Enabled the Kind in `config/tests/samples/create/harness.go`.
- **Fixtures & Mutability**: Created minimal and maximal fixtures under `pkg/test/resourcefixture/testdata/basic/oracledatabase/v1alpha1/oracledatabasedbsystem/` with `OracleDatabaseODBNetwork`, `OracleDatabaseODBSubnet`, `SecretManagerSecret`, and `SecretManagerSecretVersion` in dependencies. Covered all spec fields and cleared all 44 corresponding missing field exceptions from `tests/apichecks/testdata/exceptions/alpha-missingfields.txt`. Recorded mock-only golden files (`_http_mock.log`, `_generated_object_*.golden.yaml`, `_identities.yaml`) with zero real-GCP HTTP or audit logs.
- **CRD & Release**: Stamped `cnrm.cloud.google.com/experimental=true` label on `OracleDatabaseDBSystem` CRD, regenerated CRDs via `./dev/tasks/generate-crds`, verified parent field conventions (`*parent.ProjectAndLocationRef`), and removed `OracleDatabaseDBSystem` from `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.


