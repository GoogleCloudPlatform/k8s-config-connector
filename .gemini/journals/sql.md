### [2026-11-19] Prepopulating SQLBlueGreenDeployment
- **Context**: Prepopulating direct KRM types, identity, reference, and judgement queue for `SQLBlueGreenDeployment` using `google.cloud.sql.v1` and `--prepopulate-resource`.
- **Learnings & Observations**:
  1. `BlueGreenDeployment` in `google.cloud.sql.v1` is defined in `google/cloud/sql/v1/cloud_sql_blue_green_deployments.proto`, added in googleapis commit `e7513c828b8db536fa12fc5493d541f323aedf90`.
  2. Following the pattern established in `apis/gkehub/generate.sh` and `apis/netapp/generate.sh`, `apis/sql/generate.sh` generates a versioned protobuf bundle `.build/googleapis-${PROTO_SHA}.pb` for `v1alpha1` while keeping `v1beta1` pinned to the stable default proto.
  3. Used Kind name `SQLBlueGreenDeployment` under API group `sql.cnrm.cloud.google.com/v1alpha1` following maintainer architectural decision.
  4. Added `cloud.google.com/go/sql v0.7.0` to `go.mod` for `cloud.google.com/go/sql/apiv1/sqlpb`.
  5. Configured `generate-mapper` with `--multiversion` and `--prepopulate-resource` across `google.cloud.sql.v1beta4,google.cloud.sql.v1`. Added backward compatibility forwarding wrappers for `v1beta1` helpers in `pkg/controller/direct/sql/mapper.go` so all existing `v1beta1` tests and fuzzers continue to pass cleanly.
  6. Added `SQLBlueGreenDeployment` to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
  7. Synchronized golden files `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` and `kind_name_violations.txt`.

### [2026-11-19] Triaging Judgement Queue for SQLBlueGreenDeployment
- **Context**: Triaged and resolved all entries in `apis/sql/judgement_queue.yaml` for `SQLBlueGreenDeployment`.
- **Learnings & Observations**:
  1. `BlueGreenDeployment` is a regional project-parented resource (`projects/{project}/locations/{location}/blueGreenDeployments/{blue_green_deployment}`), resolved using inlined `*parent.ProjectAndLocationRef`.
  2. `source_instance` is an authoritative proto reference to `sqladmin.googleapis.com/Instance`, modeled as `SourceInstanceRef *refsv1beta1.SQLInstanceRef` (`json:"sourceInstanceRef"`) and mapped automatically by `generate-mapper`.
  3. `CreateBlueGreenDeploymentRequest` has a required `blue_green_deployment_id` client parameter, confirming user-specified ID and conformance with `identity.IdentityV2`.
  4. Selected canonical v1 pattern `projects/{project}/locations/{location}/blueGreenDeployments/{blueGreenDeployment}` to resolve `identity-multi-pattern`.
  5. Removed unverified `resource-docs` link guess as public REST documentation page is not yet live.

### [2026-11-19] Direct Controller, Fuzzer, and E2E Fixtures for SQLBlueGreenDeployment
- **Context**: Implemented direct controller, fuzzer, and recorded E2E fixtures against real GCP for `SQLBlueGreenDeployment`.
- **Learnings & Observations**:
  1. **LRO Polling with SqlOperationsClient**: `BlueGreenDeploymentsClient.CreateBlueGreenDeployment` and `DeleteBlueGreenDeployment` return Cloud SQL Admin operations (`*sqlpb.Operation`). The controller configures `SqlOperationsClient` (`NewSqlOperationsRESTClient`) and polls operation completion (`pollOperation`) until `Operation_DONE`, checking `op.GetError()`.
  2. **Immutable Resource Reconciliation**: `SQLBlueGreenDeployment` has no `Update` RPC on GCP. In `Update`, the controller validates drift via `common.CompareGreenfieldSpec` and updates status in-place.
  3. **source_instance Normalization**: GCP returns `sourceInstance` in `GetBlueGreenDeployment` as the short instance ID (`sqlinstance-...`) instead of the full path (`projects/{project}/instances/{instance}`) provided on Create. In `Update`, a normalizer strips the resource prefix so both desired and actual compare as the short instance ID, avoiding false immutable field modification diffs during re-reconciliation.
  4. **Reference Resolution**: `SourceInstanceRef` (`*refsv1beta1.SQLInstanceRef`) is resolved in `AdapterForObject` via `refsv1beta1.ResolveSQLInstanceRef` to format `External` as `projects/{project}/instances/{instance}`. In `Export`, any unqualified instance name is prefixed with `projects/{project}/instances/` so exported manifests can be re-resolved.
  5. **Real GCP Fixtures & Prerequisites**: Cloud SQL Blue-Green deployment requires the source `SQLInstance` to have automated backups and binary logging enabled (`settings.backupConfiguration.enabled: true`, `binaryLogEnabled: true`). Minimal and maximal fixtures (`MYSQL_8_0` source, maximal specifying `MYSQL_8_4` target database version) were recorded and verified against real GCP with all validation checks passing.

### [2026-12-18] Adding settings.insightsConfig.enhancedQueryInsightsEnabled, settings.finalBackupConfig, settings.retainBackupsOnDelete to SQLInstance
- **Context**: Added support for `settings.insightsConfig.enhancedQueryInsightsEnabled`, `settings.finalBackupConfig`, and `settings.retainBackupsOnDelete` to `SQLInstance` (`sql.cnrm.cloud.google.com/v1beta1`) via direct controller.
- **Learnings & Observations**:
  1. **Enterprise Plus Requirement**: `enhancedQueryInsightsEnabled` is an Enterprise Plus feature. Enabling it on an `ENTERPRISE` instance triggers GCP API error: `"Invalid request: Enterprise Plus features for Query insights are not supported for this instance type."` To use it, `settings.edition: ENTERPRISE_PLUS` and preset tiers (e.g., `db-perf-optimized-N-2`) are required.
  2. **FinalBackupConfig Validation**: Cloud SQL Admin API rejects `retentionDays` when `enabled` is false (`"Invalid request: Final backup retention days cannot be set when final backup is disabled.."`).
  3. **Proto Wrapper Types**: In `google/cloud/sql/v1beta4/cloud_sql_resources.proto`, optional fields use `google.protobuf.BoolValue` and `google.protobuf.Int32Value` wrappers.
  4. **Unset Contract & Defaults Preservation**: In `sqlinstance_defaults.go`, preserving live GCP values when `finalBackupConfig`, `retainBackupsOnDelete`, or `enhancedQueryInsightsEnabled` are omitted from `spec` ensures zero mutating calls during re-reconciliation and prevents upgrade diffs.

### [2026-12-18] Adding settings.dataDiskProvisionedIops and settings.dataDiskProvisionedThroughput to SQLInstance
- **Context**: Added `settings.dataDiskProvisionedIops` and `settings.dataDiskProvisionedThroughput` to `SQLInstance` (`sql.cnrm.cloud.google.com/v1beta1`) via the direct controller.
- **Learnings & Observations**:
  1. **Cloud SQL Hyperdisk Balanced Constraints**:
     - `dataDiskProvisionedIops` and `dataDiskProvisionedThroughput` are only supported for `diskType: HYPERDISK_BALANCED`.
     - Hyperdisk Balanced requires `edition: ENTERPRISE_PLUS` and high-performance machine types (e.g. `tier: db-c4a-highmem-2`); standard N series or general custom tiers fail validation.
     - Hyperdisk Balanced in Cloud SQL enforces a minimum disk size of 20 GB (`diskSize: 20`).
  2. **Change Cookie Comparison in Controller**:
     - `CompareLastModifiedCookie` in `sqlinstance_controller.go` converts desired and actual instances to `pb.DatabaseInstance` for proto hashing. When proto definitions lack new fields or unmarshal via protojson with `DiscardUnknown: true`, cookie comparison can falsely report up-to-date.
     - Added explicit checks for `DataDiskProvisionedIops` and `DataDiskProvisionedThroughput` in `CompareLastModifiedCookie` (similar to `DatabaseVersion`) so desired field changes trigger the update flow rather than silently matching the stale creation cookie.
  3. **MockGCP Alignment**:
     - Wrapped the HTTP mux in `mockgcp/mocksql/service.go` to capture and preserve `dataDiskProvisionedIops`, `dataDiskProvisionedThroughput`, and `dataDiskType: HYPERDISK_BALANCED` across instance creation, patching, and fetching. This prevents spurious diffs during re-reconciliation.

### [2026-12-18] Adding settings.connectionPoolConfig to SQLInstance
- **Context**: Added `settings.connectionPoolConfig` support to `SQLInstance` (`sql.cnrm.cloud.google.com/v1beta1`) using the Direct controller approach.
- **Learnings & Observations**:
  1. **Proto & SDK Alignment**: `google.cloud.sql.v1beta4` in the pinned upstream googleapis commit lacked `connection_pool_config` (which was introduced in `google.cloud.sql.v1`). Added proto patches to `pkg/gcpclients/Makefile`, `mockgcp/apply-proto-patches.sh`, and `dev/tools/controllerbuilder/generate-proto.sh`.
  2. **JSON Number vs String Serialization**: `pooler_count` in proto3 must be defined as `int32` (matching the official `sqlpb` schema), because proto3 JSON serializes `int64` as a string (`"1"`), which breaks unmarshaling into `google.golang.org/api/sqladmin/v1beta4.ConnectionPoolConfig.PoolerCount` (an `int64` expecting a JSON integer).
  3. **Find() 404 Check**: `Find()` in `sqlinstance_controller.go` was returning `false, nil` on *any* error from `sqlInstancesClient.Get()`. Updated to explicitly check `direct.IsNotFound(err)` so transient or unmarshaling errors do not falsely trigger creation attempts resulting in 409 conflict loops.
  4. **Cookie & Drift Diffing**: `sqlinstance_equality.go` compares `ConnectionPoolConfig` including `flags` order-insensitively via `DiffConnectionPoolFlagsLists`. In `sqlinstance_defaults.go`, `ConnectionPoolConfig` is preserved from `actual` when unset in `spec` (`nil`-preserves-live-state), satisfying backward compatibility and the omitted-field contract.
  5. **Fuzzer Order**: `NewKRMTypedSpecFuzzer_NoProto` accepts `(specFromAPI, specToAPI)` and skips `FuzzStatus` when status mappers are nil, making it suitable for `SQLInstance`'s spec-only roundtrip fuzzer.

