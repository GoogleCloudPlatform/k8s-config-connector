# ManagedKafka Journal

### [2026-06-15] Underscores in URL Template Variable Matching
- **Context**: Implementing IdentityV2 for `ManagedKafkaConnectCluster`.
- **Problem**: The GCP URL path contains the placeholder `{connect_cluster}`, which `gcpurls.Template` parses. It then attempts to find a matching field in the identity struct by converting both the template placeholder and Go struct fields to lower case and matching them. A Go field named `ConnectCluster` is lower-cased to `"connectcluster"`, which does not match the lower-cased template placeholder `"connect_cluster"`, leading to a runtime panic during initialization.
- **Solution**: Named the struct field exactly `Connect_cluster string`. The lower-cased field name is `"connect_cluster"`, which matches the placeholder `"connect_cluster"` perfectly, resolving the initialization panic.
- **Impact**: When implementing IdentityV2 for other resources with underscores in their URL template path parameters, ensure that the Go struct field retains the underscore (e.g. `Field_name`) to match the placeholder.

### [2026-10-29] ManagedKafkaACL ParentRef and Etag
- **Context**: Triaging judgement queue and finalizing types for `ManagedKafkaACL`.
- **Problem**: `ManagedKafkaACL` is a child resource of `ManagedKafkaCluster` (`.../clusters/{cluster}/acls/{acl}`). The generator guessed `.spec.clusterRef`, and placed `etag` in Spec because the proto lacked `OUTPUT_ONLY`.
- **Solution**: Replaced `projectRef`, `location`, and guessed `clusterRef` with `ParentRef *ClusterRef` per the single-parent rule (using the existing `ClusterRef` type from `v1alpha1`). Moved `etag` from `Spec` to `ObservedState`, regenerated types, identity, mapper, controller, and fuzzer.
- **Impact**: Child resources under `ManagedKafkaCluster` must use `spec.parentRef *ClusterRef`. All ancestor segments are resolved from `parentRef`.

### [2026-11-02] ManagedKafkaACL Direct Controller, Concurrency Control, and E2E Testing
- **Context**: Implementing Greenfield direct controller, fuzzer, and recording E2E fixtures for `ManagedKafkaACL`.
- **Problem**:
  1. `UpdateAcl` requires `etag` for concurrency control. Because `etag` is modelled in `ObservedState`, `CompareGreenfieldSpec` constructs `resource` from desired spec without `etag`.
  2. GCP Managed Kafka enforces specific ACL resource pattern IDs: `cluster`, `allTopics`, `allConsumerGroups`, `allTransactionalIds`, or path patterns (`topic/{name}`). Arbitrary resource IDs are rejected by GCP.
  3. E2E tests for `ManagedKafkaACL` require a `ManagedKafkaCluster` dependency. Cluster provisioning and deletion take ~5-10 minutes each.
- **Solution**:
  1. In `Update`, explicitly set `resource.Etag = a.actual.Etag` before calling `UpdateAcl`.
  2. Configured test fixtures using canonical valid ACL IDs: `resourceID: cluster` for minimal fixture and `resourceID: allTopics` for maximal fixture.
- **Impact**: Greenfield direct controller reconciliation, roundtrip fuzzer, and real-GCP recorded fixtures verified for `ManagedKafkaACL`.

### [2026-11-05] ManagedKafkaConnector ParentRef and ConnectClusterRef
- **Context**: Triaging judgement queue and finalizing types for `ManagedKafkaConnector`.
- **Problem**: `ManagedKafkaConnector` is a child resource under `ManagedKafkaConnectCluster` (`projects/{project}/locations/{location}/connectClusters/{connect_cluster}/connectors/{connector}`). Initially, `judgement_queue.yaml` flagged `parent-ref-not-modelled`, `identity-root-unknown`, and `location-or-parent-ref` because `ConnectClusterRef` was not yet generated/registered for `ManagedKafkaConnectCluster`.
- **Solution**: Added `ManagedKafkaConnectCluster:ConnectCluster` to `generate-identity` in `apis/managedkafka/generate.sh`, generating `managedkafkaconnectcluster_reference.generated.go` (`ManagedKafkaConnectClusterRef`). Modelled `spec.parentRef *ManagedKafkaConnectClusterRef` in `ManagedKafkaConnectorSpec` and resolved all judgement queue entries for `ManagedKafkaConnector` as edited. Regenerated types, identity, CRD, and deepcopy.
- **Impact**: Child resources under `ManagedKafkaConnectCluster` reference `spec.parentRef *ManagedKafkaConnectClusterRef`, deriving project, location, and connect cluster identity from `parentRef`.

### [2026-11-06] ManagedKafkaConnector Direct Controller, Re-reconciliation, and Kafka Connect Config Normalization
- **Context**: Implementing Greenfield direct controller, fuzzer, and recording E2E fixtures for `ManagedKafkaConnector`.
- **Problem**:
  1. The Apache Kafka Connect framework automatically injects `"name": "<connector-name>"` into the connector's configuration key-value map (`configs`).
  2. In `Update`, `common.CompareGreenfieldSpec` compared the desired spec configs (which omitted `"name"`) against actual configs returned by GCP (which contained `"name": "<connector-name>"`), triggering a false diff and sending an unnecessary `PATCH` update on every reconciliation cycle.
  3. Re-reconciliation failed due to this recurring diff.
- **Solution**:
  1. Implemented a `normalize` function in `Update` passed to `common.CompareGreenfieldSpec` that deletes `"name"` from proto configs if not explicitly specified in `desired.Spec.Configs`.
  2. In `AdapterForObject`, ensured `common.NormalizeGreenfieldReferences` is called prior to `GetIdentity`.
  3. In `Export`, explicitly populated `obj.Spec.ParentRef` and `obj.Spec.ResourceID` from the resource identity.
- **Impact**: Clean re-reconciliation with zero false diffs, and real-GCP golden logs recorded and verified for both minimal and maximal fixtures.

### [2026-11-28] ManagedKafkaSchemaRegistry Parent and Location Modelling
- **Context**: Triaging judgement queue and finalizing types for `ManagedKafkaSchemaRegistry`.
- **Details**: `ManagedKafkaSchemaRegistry` is a regional project-parented resource (`projects/{project}/locations/{location}/schemaRegistries/{schema_registry}`).
- **Resolution**: Modelled parent hierarchy by inlining `*parent.ProjectAndLocationRef` in `ManagedKafkaSchemaRegistrySpec` following `references/PARENT_AND_IDENTITY.md` (Case A). Replaced separate `ProjectRef` and `Location` fields. Resolved all `judgement_queue.yaml` entries (`untriaged-bulk-generation` and `location-or-parent-ref`) as edited. Controller and round-trip fuzzer verified.

### [2026-11-28] ManagedKafkaSchemaRegistry Direct Controller, E2E Fixtures, and Resource ID Format
- **Context**: Greenfield Step 2 implementation of direct controller, fuzzer, and E2E fixtures recorded against real GCP for `ManagedKafkaSchemaRegistry`.
- **Problem**:
  1. GCP SchemaRegistry instance ID does not allow hyphens `-`; only letters, numbers, and underscores `_` are permitted (`googleapi: Error 400: ... not in valid format, must be composed of letters, numbers, or underscores`). Using `${uniqueId}` with a hyphen separator in `metadata.name` caused creation to fail with 400.
  2. `SchemaRegistry` does not have an Update RPC or mutable fields; it is immutable once created.
- **Solution**:
  1. Configured fixture names without hyphens: `metadata.name: managedkafkaschemaregistry${uniqueId}` for minimal and `spec.resourceID: schemaregistry_${uniqueId}` for maximal.
  2. In `AdapterForObject`, ensured `common.NormalizeGreenfieldReferences(ctx, reader, obj, nil)` is called.
  3. Omitted `update.yaml` as the resource has no mutable fields and no Update RPC. Recorded golden HTTP logs, identities, golden objects, and audit probe markers against real GCP.
- **Impact**: Clean creation, re-reconciliation, and deletion with 7/7 HTTP Lifecycle checks passing.

### [2026-11-29] ManagedKafkaSchemaRegistry MockGCP Implementation and Alignment
- **Context**: Greenfield Step 3 implementation of MockGCP and alignment for `ManagedKafkaSchemaRegistry`.
- **Details**:
  1. Implemented `managedKafkaSchemaRegistry` in `mockgcp/mockmanagedkafka/schemaregistry.go` embedding `schemaregistrypb.UnimplementedManagedSchemaRegistryServer` from `cloud.google.com/go/managedkafka/schemaregistry/apiv1/schemaregistrypb`.
  2. Implemented CRUD handlers: `GetSchemaRegistry`, `CreateSchemaRegistry`, `ListSchemaRegistries`, and `DeleteSchemaRegistry`.
  3. Populated output-only `contexts` (`["projects/{project}/locations/{location}/schemaRegistries/{schema_registry}/contexts/."]`) on write and read paths.
  4. Registered gRPC server and HTTP client via `schemaregistrypb.RegisterManagedSchemaRegistryServer` and `schemaregistrypb.NewManagedSchemaRegistryClient` in `mockgcp/mockmanagedkafka/service.go`.
  5. Added `ManagedKafkaSchemaRegistry` to supported GroupKinds in `config/tests/samples/create/harness.go`.
  6. Generated `_http_mock.log` files and confirmed zero discrepancies against real GCP golden logs in both minimal and maximal fixtures (`TestGoldenLogAlignment` passes with zero errors).

### [2026-12-10] ManagedKafkaSchemaConfig Prepopulation
- **Context**: Greenfield Step 1a mechanical prepopulation for `ManagedKafkaSchemaConfig`.
- **Details**:
  1. Proto package is `google.cloud.managedkafka.schemaregistry.v1` (`message SchemaConfig`).
  2. Added `--resource ManagedKafkaSchemaConfig:SchemaConfig` to `generate-types` (with `--prepopulate-resource`) and `generate-identity` in `apis/managedkafka/generate.sh`.
  3. Generated types (`managedkafkaschemaconfig_types.go`), identity, reference, conformance test, and CRD YAML.
  4. Added `ManagedKafkaSchemaConfig` to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle` in strict alphabetical order.
  5. Updated `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` for untriaged fields. All judgement queue entries left open for Step 1b triage.

### [2026-12-10] ManagedKafkaSchemaConfig ParentRef and Judgement Queue Triage
- **Context**: Greenfield Step 1b triage of judgement queue and finalization of direct KRM types and identity for `ManagedKafkaSchemaConfig`.
- **Details**:
  1. `ManagedKafkaSchemaConfig` is a child resource under `ManagedKafkaSchemaRegistry` (`projects/{project}/locations/{location}/schemaRegistries/{schema_registry}/config/{subject}`).
  2. Modelled parent hierarchy as required, immutable `spec.parentRef *ManagedKafkaSchemaRegistryRef` per single-parent rule (Case B in `references/PARENT_AND_IDENTITY.md`), removing `projectRef` and `location`.
  3. Locked in canonical subject config pattern (`projects/{project}/locations/{location}/schemaRegistries/{schema_registry}/config/{subject}`) via `--pattern` flag on `generate-identity` in `apis/managedkafka/generate.sh`.
  4. The proto defines no output-only fields; verified `ObservedState` is commented out.
  5. Resolved all judgement queue entries for `ManagedKafkaSchemaConfig` in `apis/managedkafka/judgement_queue.yaml`.
  6. Re-recorded `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` for the replacement of `location` and `projectRef` with `parentRef`.
  7. Verification tests in `tests/apichecks` and `apis/managedkafka` all pass.

### [2026-12-10] ManagedKafkaSchemaConfig Direct Controller, E2E Fixtures, and Update RPC Mapping
- **Context**: Greenfield Step 2 implementation of direct controller, fuzzer, and E2E fixtures recorded against real GCP for `ManagedKafkaSchemaConfig`.
- **Details**:
  1. The GCP API for `SchemaConfig` does not provide a separate `CreateSchemaConfig` RPC; creation is performed via `UpdateSchemaConfig` (PUT on the subject config URL).
  2. `UpdateSchemaConfigRequest` takes `name`, `compatibility`, and `normalize` directly at the top level of the request rather than embedding a `schema_config` sub-message.
  3. Controller implementation in `Create` and `Update` maps `spec.compatibility` and `spec.normalize` to `UpdateSchemaConfigRequest`.
  4. Parent `ManagedKafkaSchemaRegistry` naming: GCP `SchemaRegistry` IDs do not allow hyphens `-`. Ensured test dependency resource names use `managedkafkaschemaregistry${uniqueId}` without hyphens.
  5. Both minimal and maximal fixtures recorded against real GCP with `RECORD_AUDIT_PROBE=1 ./hack/record-gcp`, passing 7/7 HTTP Lifecycle checks cleanly. Round-trip fuzzer verified.

### [2026-12-10] ManagedKafkaSchemaConfig MockGCP Implementation and Alignment
- **Context**: Greenfield Step 3 implementation of MockGCP and alignment for `ManagedKafkaSchemaConfig`.
- **Details**:
  1. Implemented `GetSchemaConfig`, `UpdateSchemaConfig`, and `DeleteSchemaConfig` in `mockgcp/mockmanagedkafka/schemaconfig.go` on `*managedKafkaSchemaRegistry`.
  2. Registered `schemaregistrypb.NewManagedSchemaRegistryClient` with `httptogrpc.EmitUnpopulated()` option in `mockgcp/mockmanagedkafka/service.go` to ensure empty scalar string fields like `alias: ""` are properly serialized in JSON responses to match real GCP behavior.
  3. Added `ManagedKafkaSchemaConfig` to mock-supported GroupKinds in `config/tests/samples/create/harness.go`.
  4. Generated `_http_mock.log` files and confirmed zero discrepancies against real GCP golden logs in both minimal and maximal fixtures (`TestGoldenLogAlignment` passes with zero errors).

### [2026-12-11] ManagedKafkaSchemaMode Prepopulation
- **Context**: Greenfield Step 1a mechanical prepopulation for `ManagedKafkaSchemaMode`.
- **Details**:
  1. Proto package is `google.cloud.managedkafka.schemaregistry.v1` (`message SchemaMode`).
  2. Added `--resource ManagedKafkaSchemaMode:SchemaMode` to `generate-types` (with `--prepopulate-resource`) and `generate-identity` in `apis/managedkafka/generate.sh`.
  3. Generated types (`managedkafkaschemamode_types.go`), identity (`managedkafkaschemamode_identity.generated.go`), reference (`managedkafkaschemamode_reference.generated.go`), conformance test (`managedkafkaschemamode_identity_generated_test.go`), and CRD YAML.
  4. Added `ManagedKafkaSchemaMode` to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle` in strict alphabetical order.
  5. Updated `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` for untriaged fields. All judgement queue entries left open for Step 1b triage.

### [2026-12-12] ManagedKafkaSchemaMode ParentRef and Judgement Queue Triage
- **Context**: Greenfield Step 1b triage of judgement queue and finalization of direct KRM types and identity for `ManagedKafkaSchemaMode`.
- **Details**:
  1. `ManagedKafkaSchemaMode` is a child resource under `ManagedKafkaSchemaRegistry` (`projects/{project}/locations/{location}/schemaRegistries/{schema_registry}/mode/{subject}`).
  2. Modelled parent hierarchy as required, immutable `spec.parentRef *ManagedKafkaSchemaRegistryRef` per single-parent rule (Case B in `references/PARENT_AND_IDENTITY.md`), removing `projectRef` and `location`.
  3. Locked in canonical subject mode pattern (`projects/{project}/locations/{location}/schemaRegistries/{schema_registry}/mode/{subject}`) via `--pattern` flag on `generate-identity` in `apis/managedkafka/generate.sh`.
  4. The proto defines no output-only fields; verified `ObservedState` is commented out in types.
  5. Resolved all judgement queue entries for `ManagedKafkaSchemaMode` in `apis/managedkafka/judgement_queue.yaml`.
  6. Re-recorded `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` for the replacement of `location` and `projectRef` with `parentRef`.
  7. Verification tests in `tests/apichecks`, `pkg/gcpurls`, and `apis/managedkafka` all pass.

### [2026-12-12] ManagedKafkaSchemaMode Direct Controller, E2E Fixtures, and Update RPC Mapping
- **Context**: Greenfield Step 2 implementation of direct controller, fuzzer, and E2E fixtures recorded against real GCP for `ManagedKafkaSchemaMode`.
- **Details**:
  1. The GCP API for `SchemaMode` does not provide a separate `CreateSchemaMode` RPC; creation is performed via `UpdateSchemaMode` (PUT on the subject mode URL).
  2. `UpdateSchemaModeRequest` takes `name` and `mode` directly at the top level of the request rather than embedding a `schema_mode` sub-message.
  3. Controller implementation in `Create` and `Update` maps `a.id.String()` and `resource.Mode` to `UpdateSchemaModeRequest`.
  4. Parent `ManagedKafkaSchemaRegistry` naming: GCP `SchemaRegistry` IDs do not allow hyphens `-`. Ensured test dependency resource names use `managedkafkaschemaregistry${uniqueId}` without hyphens.
  5. Both minimal and maximal fixtures recorded against real GCP with `RECORD_AUDIT_PROBE=1 ./hack/record-gcp`, passing 7/7 HTTP Lifecycle checks cleanly. Round-trip fuzzer verified.

### [2026-12-12] ManagedKafkaSchemaMode MockGCP Implementation and Alignment
- **Context**: Greenfield Step 3 implementation of MockGCP and alignment for `ManagedKafkaSchemaMode`.
- **Details**:
  1. Implemented `GetSchemaMode`, `UpdateSchemaMode`, and `DeleteSchemaMode` in `mockgcp/mockmanagedkafka/schemamode.go` on `managedKafkaSchemaRegistry`.
  2. Implemented parent `SchemaRegistry` existence validation returning `codes.NotFound` when parent schema registry does not exist.
  3. `GetSchemaMode`, `UpdateSchemaMode`, and `DeleteSchemaMode` store and retrieve `schemaregistrypb.SchemaMode`, returning exact GCP-aligned status codes and payloads.
  4. Registered `ManagedKafkaSchemaMode` under `ShouldRunOnMockGCP` in `config/tests/samples/create/harness.go`.
  5. Generated `_http_mock.log` files and confirmed zero discrepancies against real GCP golden logs in both minimal and maximal fixtures (`TestGoldenLogAlignment` and mock E2E fixtures presubmit pass with zero errors).

### [2026-12-13] ManagedKafkaConsumerGroup Prepopulation
- **Context**: Greenfield Step 1a prepopulation of types, identity, reference, mapper, and judgement queue for `ManagedKafkaConsumerGroup`.
- **Details**:
  1. Replaced legacy/stale handwritten stub files (`managedkafkaconsumergroup_identity.go`, `managedkafkaconsumergroup_reference.go`, `consumergroup_mappings.go`, `managedkafkaconsumergroup_fuzzer.go`) with modern `generate-types --prepopulate-resource` and `generate-identity`.
  2. In `apis/managedkafka/generate.sh`, added `ManagedKafkaConsumerGroup:ConsumerGroup` to the `--prepopulate-resource` `generate-types` block and the `generate-identity` command.
  3. `ConsumerGroup.topics` contains `ConsumerTopicMetadata`, which maps `int32` partition keys to `ConsumerPartitionMetadata`. Because protobuf map keys in this field are `int32`, `controllerbuilder` skipped generating field definitions for `ConsumerTopicMetadata`.
  4. Modeled `ConsumerTopicMetadata` with `Partitions map[string]ConsumerPartitionMetadata` and `ConsumerPartitionMetadata` in `apis/managedkafka/v1alpha1/managedkafkaconsumergroup_types.go`, avoiding empty object schema in the CRD and eliminating any need for `knownInvalidCRDs` allowlist entries.
  5. Implemented bidirectional mapper functions `ConsumerTopicMetadata_v1alpha1_FromProto`, `ConsumerTopicMetadata_v1alpha1_ToProto`, `ConsumerPartitionMetadata_v1alpha1_FromProto`, and `ConsumerPartitionMetadata_v1alpha1_ToProto` with string-int32 key conversions in `pkg/controller/direct/managedkafka/managedkafkaconsumergroup_mapper.go`.
  6. Added `ManagedKafkaConsumerGroup` to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
  7. Recorded untriaged entries in `apis/managedkafka/judgement_queue.yaml` with `status: open`.
  8. Verified idempotency of `./apis/managedkafka/generate.sh`, and tests pass cleanly across `apis/managedkafka/...`, `pkg/controller/direct/managedkafka/...`, and `tests/apichecks/...`.

### [2026-12-13] ManagedKafkaConsumerGroup Judgement Queue Triage and KRM Types Finalization
- **Context**: Greenfield Step 1b triage of judgement queue and finalization of direct KRM types and identity for `ManagedKafkaConsumerGroup`.
- **Details**:
  1. `ManagedKafkaConsumerGroup` is a child resource under `ManagedKafkaCluster` (`projects/{project}/locations/{location}/clusters/{cluster}/consumerGroups/{consumer_group}`).
  2. Modelled parent hierarchy as required, immutable `spec.parentRef *ClusterRef` per single-parent rule (Case B in `references/PARENT_AND_IDENTITY.md`), reusing existing `ClusterRef` from `apis/managedkafka/v1alpha1` and removing `projectRef` and `location`.
  3. Enforced `+required` validation marker on `ConsumerPartitionMetadata.Offset` per `required-not-enforced` queue entry.
  4. Triaged and resolved all entries for `ManagedKafkaConsumerGroup` in `apis/managedkafka/judgement_queue.yaml`.
  5. Recorded deferred reference entry in `tests/apichecks/testdata/exceptions/refs_deferred.txt` for `spec.topics` (map from Kafka topic string to `ConsumerTopicMetadata`).
  6. Updated `tests/apichecks/testdata/exceptions/alpha-missingfields.txt`.
  7. Generated types, CRD, and deepcopy, verifying zero diff on `./apis/managedkafka/generate.sh` and passing all tests across `apis/managedkafka/...`, `pkg/controller/direct/managedkafka/...`, and `tests/apichecks/...`.

### [2026-12-13] ManagedKafkaConsumerGroup Direct Controller, Fuzzer, and E2E Fixtures
- **Context**: Greenfield Step 2 implementation of direct controller, fuzzer, and E2E fixtures for `ManagedKafkaConsumerGroup`.
- **Details**:
  1. Generated direct controller (`pkg/controller/direct/managedkafka/managedkafkaconsumergroup_controller.go`) and fuzzer (`pkg/controller/direct/managedkafka/managedkafkaconsumergroup_fuzzer.generated.go`) using one-shot `controllerbuilder` commands without adding them to `apis/managedkafka/generate.sh`.
  2. Updated `pkg/controller/resourceconfig/static_config.go` using `python3 dev/tasks/generate_static_config.py`.
  3. Removed `ManagedKafkaConsumerGroup` from `tests/e2e/ratcheting.go` to opt into re-reconciliation testing.
  4. Added minimal and maximal E2E fixtures covering all spec fields (`parentRef`, `topics`, `partitions`, `offset`, `metadata`) under `pkg/test/resourcefixture/testdata/basic/managedkafka/v1alpha1/managedkafkaconsumergroup/`.
  5. Updated `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` via `TestCRDFieldPresenceInTestsForAlpha`.
  6. GCP API constraint: In GCP Managed Kafka, `ConsumerGroup` has no `CreateConsumerGroup` RPC method. Consumer groups are created dynamically by Kafka client applications connecting over the Kafka binary protocol. The GCP API only provides `Get`, `List`, `Delete`, and `Update` (PATCH) to inspect or modify existing consumer group offsets. Calling `UpdateConsumerGroup` on a non-existent consumer group returns `404: The consumer group does not exist`. Because KCC reconciles against GCP APIs and cannot execute in-VPC Kafka data-plane client traffic, recording against real GCP returns 404 on create. The controller correctly implements `Create` returning "create not supported", and lifecycle testing will be fully aligned and validated in Step 3 via MockGCP.
  7. In `Export()`, set `metadata.name` using `a.id.ConsumerGroup` instead of `a.id.String()` to ensure a valid RFC 1123 resource name.
  8. Per maintainer decision (#18323 / #18327), modeled `ManagedKafkaConsumerGroup` as an observe-and-delete resource (read-only + delete) to avoid rewinding live consumer offsets. `spec.topics` was moved to `status.observedState`. `Update()` is a no-op on GCP that refreshes `status.observedState` and `status.externalRef`. `Create()` returns "create not supported". The round-trip fuzzer uses `NewKRMTypedFuzzer` with `f.StatusField(".topics")`. E2E test fixtures have `parentRef` only without `spec.topics`, and `update.yaml` is omitted as there are no mutable spec fields. Golden file simulation and lifecycle verification will be covered in Step 3 MockGCP.
  9. Real GCP recording: Per maintainer guidance, minimal and maximal fixtures were recorded against pre-seeded consumer groups on cluster `kcc-e2e-kafka-cluster` (`kcc-e2e-cg-minimal` and `kcc-e2e-cg-maximal`), omitting `dependencies.yaml`. Generated authentic real-GCP golden files (`_http.log`, `_http_report.md`, `_audit_probe.log`, `_generated_object_*.golden.yaml`, and `_identities.yaml`) using `RECORD_AUDIT_PROBE=1 ./hack/record-gcp`.













