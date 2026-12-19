### [2026-06-29] SQLAdminBackup Greenfield Types Generation
- **Context**: Implementing direct types, CRD, and IdentityV2 for `SQLAdminBackup` under Issue #10298.
- **Problem**: The issue description pinned the GCP service to `google.cloud.sqladmin.v1` and the resource to `SQLAdminBackup:Backup`. However, the actual proto package and messages are structured as `google.cloud.sql.v1` and `BackupRun` in the official googleapis. Attempting to use the suggested fields resulted in "proto: not found" errors.
- **Solution**: Set the `--service` flag to `google.cloud.sql.v1` and the `--resource` flag to `SQLAdminBackup:BackupRun`. This successfully mapped to the proto definitions and allowed types, CRD, and IdentityV2 generation. KMS reference fields (`KMSCryptoKeyRef`) and instance reference fields (`SQLInstanceRef`) were then added manually to `sqladminbackup_types.go` to conform to KCC standards.
- **Impact**: The next agent implementing the SQLAdminBackup controller or mappers can build directly on these types and use `BackupRun` as the underlying GCP proto.

### [2026-10-15] SQLSSLCert Direct Controller Migration
- **Context**: Implementing direct controller and recording/verifying test fixtures for brownfield `SQLSSLCert` under Issue #13993.
- **Problem**: `SQLSSLCert` has a server-generated resource ID (`sha1Fingerprint`). Furthermore, `privateKey` and `serverCaCert` are returned only on initial cert creation in `SslCertsInsertResponse`, not during subsequent `Get` calls.
- **Solution**: Followed the 4 rules in `kcc-direct-service-generated-id` to guard `Find()` when ID is unset, leave ID out of create payload, use `createOp.SetSpecResourceID()` upon creation, and validate in `GetIdentity()`. Preserved `privateKey` and `serverCaCert` in adapter status across reconciliations. Added `k8s.ReconcilerTypeDirect` to `SupportedControllers` in `static_config.go` and verified dual-testing with MockGCP.

### [2026-11-17] SQLAdminBackup Greenfield Direct Controller and Fixtures
- **Context**: Greenfield implementation of direct controller, round-trip fuzzer, and real-GCP E2E fixtures for `SQLAdminBackup` under Issue #15956.
- **Problem**:
  1. `BackupRun` identifiers are server-generated numeric timestamps (int64). Following `kcc-direct-service-generated-id`: `GetIdentity` must not fall back to `metadata.name` when `spec.resourceID` is empty; `Find()` must guard against empty ID before creation; and `status.externalRef` (`projects/{project}/backups/{id}`) is returned on subsequent reconciliations.
  2. `Insert` returns a long-running `*sqlpb.Operation` which must be polled via `SqlOperationsClient` until `status == DONE`. The server-generated ID is extracted from `op.BackupContext.BackupId` or `op.TargetId`.
  3. `SqlBackupRunsClient.Get` requires `Instance`, which is resolved from `spec.instanceRef`. In `AdapterForObject`, resolving `spec.instanceRef` sets `instanceRef.External`, and `CompareGreenfieldSpec` normalizer ensures `desiredProto.Instance` matches `actualProto.Instance`.
  4. Real GCP returns `databaseVersion` in `BackupRun` response payload, but it is not in the vendored proto in `.build/googleapis.pb`. Added `google.cloud.sql.v1.BackupRun` to `discardUnknown = true` in `pkg/test/httplogreport/validator/protovalidate.go`.
  5. The target `SQLInstance` must have `backupConfiguration.enabled: true` for on-demand backups to succeed.
- **Solution & Impact**: Implemented direct controller with REST clients `SqlBackupRunsClient` and `SqlOperationsClient`, verified fuzzer round-tripping with `TestFocusedMappers`, and recorded `sqladminbackup-minimal` and `sqladminbackup-maximal` fixtures passing all 7 automated validation checks against real GCP.

### [2026-12-11] SQLAdminCustomerManagedCertificateConfig Greenfield Types Prepopulation
- **Context**: Prepopulating initial direct types, identity, reference, and `judgement_queue.yaml` for `SQLAdminCustomerManagedCertificateConfig` under Issue #17736.
- **Details**:
  1. The resource proto message is `google.cloud.sql.v1.CustomerManagedCertificateConfig` located in `cloud_sql_resources.proto` with RPCs in `cloud_sql_ssl_certs.proto`.
  2. The proto message itself lacks a `(google.api.resource)` annotation, but `cloud_sql_resources.proto` defines `option (google.api.resource_definition)` for `cloudsql.googleapis.com/CustomerManagedCertificate` with pattern `projects/{project}/instances/{instance}/customerManagedCertificates/{certificate_bundle}`.
  3. Configured `apis/sqladmin/generate.sh` with `PROTO_SHA="0e66c1130c431fd5a28e8d2e7f2dee012b1e76b6"`, `generate-types --prepopulate-resource`, `generate-identity --pattern SQLAdminCustomerManagedCertificateConfig=projects/{project}/instances/{instance}/customerManagedCertificates/{customerManagedCertificate}`, and `generate-mapper --prepopulate-resource`.
  4. Added `SQLAdminCustomerManagedCertificateConfig` to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
  5. Updated `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` and `kind_name_violations.txt` with golden output for `SQLAdminCustomerManagedCertificateConfig`.

### [2026-12-11] SQLAdminCustomerManagedCertificateConfig Greenfield Types Judgement Queue Triage
- **Context**: Triaging `judgement_queue.yaml` and finalizing direct types and identity for `SQLAdminCustomerManagedCertificateConfig` under Issue #17825.
- **Details**:
  1. Resource is a child of `SQLInstance` (`projects/{project}/instances/{instance}`). Per Case B of `PARENT_AND_IDENTITY.md`, replaced `ProjectRef` and `Location` with a required immutable `ParentRef *refsv1beta1.SQLInstanceRef`.
  2. Implemented the standard `refs.Ref` interface methods on `SQLInstanceRef` in `apis/refs/v1beta1/sqlinstanceref.go`, with fallback strictly reading from `status.selfLink` (conforming to the `NormalizeWithFallback` contract in `interface.go` to prevent unready resources from resolving), enabling controllerbuilder's `generate-identity` to resolve `spec.parentRef`.
  3. Resolved all 5 entries in `apis/sqladmin/judgement_queue.yaml`: `untriaged-bulk-generation`, `identity-not-in-cai`, `identity-root-unknown`, `verify-resource-docs-link`, and `location-parent-unknown`. Removed the guess comment and updated resource-docs link.
  4. Re-ran `./apis/sqladmin/generate.sh` to regenerate CRD, identity, and mappers. Added unit tests for `SQLInstanceRef` normalization and `SQLAdminCustomerManagedCertificateConfig.GetIdentity()`.

### [2026-12-11] SQLAdminCustomerManagedCertificateConfig Greenfield Controller, Fixtures, and Fuzzer
- **Context**: Implementing direct controller, round-trip fuzzer, and E2E test fixtures for `SQLAdminCustomerManagedCertificateConfig` under Issue #17857.
- **Details**:
  1. Autogenerated direct controller (`sqladmincustomermanagedcertificateconfig_controller.go`) and round-trip fuzzer (`sqladmincustomermanagedcertificateconfig_fuzzer.generated.go`) using one-shot `controllerbuilder generate-controller` and `generate-fuzzer` commands.
  2. The underlying GCP service is `SqlSslCertsService` (`cloud.google.com/go/sql/apiv1.SqlSslCertsClient`) and operations are managed via `SqlOperationsClient` (`cloud.google.com/go/sql/apiv1.SqlOperationsClient`).
  3. Lifecycle methods:
     - `Create`: Calls `UpdateCustomerManagedCertificate` with `AllowMissing: true` and polls the returned operation until `DONE`, then reloads observed state via `ListCustomerManagedCertificates`.
     - `Find`: Calls `ListCustomerManagedCertificates` and matches by bundle name (`a.id.CustomerManagedCertificate`).
     - `Update`: Diffs declared spec using `common.CompareGreenfieldSpec`, issues `UpdateCustomerManagedCertificate` with `UpdateMask` and polls operation until `DONE`.
     - `Delete`: Calls `DeleteCustomerManagedCertificate` and polls operation until `DONE`, treating 404 / NotFound cleanly as successful deletion.
     - `Export`: Constructs KRM object with `spec.parentRef.external = a.id.ParentString()`.
  4. Created minimal (`sqladmincustomermanagedcertificateconfig-minimal`) and maximal (`sqladmincustomermanagedcertificateconfig-maximal`) E2E fixtures with `SQLInstance` dependency and valid PEM-encoded certificate bundles. Verified alpha missing field coverage (`TestCRDFieldPresenceInTestsForAlpha`).
  5. Verified 200-seed fuzzer round-trip (`FOCUS=SQLAdminCustomerManagedCertificateConfig go test -v ./pkg/fuzztesting/fuzztests -run TestFocusedMappers`).
  6. **Real GCP Observation**: Calling `SqlSslCertsService.ListCustomerManagedCertificates` or `UpdateCustomerManagedCertificate` on live GCP production endpoints (via GAPIC REST, gRPC, and `gcloud sql ssl customer-managed-certs`) returns HTTP 404 `Method not found` / gRPC `Unimplemented` because customer-managed certificate bundle management is currently unreleased / allowlist-restricted on Google's public Cloud SQL API gateways.





