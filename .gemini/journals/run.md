### [2026-12-04] Greenfield RunInstance Prepopulation and Client Library Alignment
- **Context**: Prepopulating direct KRM types, identity, and judgement queue for `RunInstance:Instance` under `run.cnrm.cloud.google.com/v1alpha1`.
- **Problem**: The `Instance` proto message includes `SandboxConfiguration` and `DefaultUriDisabled`, which require `cloud.google.com/go/run` at `v1.25.0` or higher to compile `mapper.generated.go`. Updating `cloud.google.com/go/run` to `v1.25.0` introduced new fields in `runpb` (`Condition.InstanceReason`, `Job.FunctionalType`, `WorkerPoolRevisionTemplate.Client`, etc.) that caused `TestFuzzRunJob` and `TestFuzzRunWorkerPool` round-trip tests to fail.
- **Solution**: Upgraded `cloud.google.com/go/run` from `v1.21.0` to `v1.25.0` in `go.mod`. Updated `runjob_fuzzer.go` and `runworkerpool_fuzzer.go` to ignore the newly introduced proto fields using `f.Unimplemented_NotYetTriaged(...)`. Added `RunInstance` to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
- **Impact**: All unit tests, fuzz tests, conformance tests, and apichecks pass cleanly, and `apis/run/generate.sh` executes idempotently.

### [2026-12-05] Greenfield RunInstance Judgement Queue Triage and Types Finalization
- **Context**: Triaging `apis/run/judgement_queue.yaml` and finalizing direct KRM types, identity, and references for `RunInstance` (`run.cnrm.cloud.google.com/v1alpha1`).
- **Decisions**:
  - Replaced separate `projectRef` and `location` with inlined `*parent.ProjectAndLocationRef`.
  - Converted `serviceAccount` to `serviceAccountRef` (`*refsv1beta1.IAMServiceAccountRef`) and `encryptionKey` to `encryptionKeyRef` (`*kmsv1beta1.KMSCryptoKeyRef`).
  - Retained `Labels map[string]string` in `RunInstanceSpec` as required for greenfield direct resources where proto defines `map<string, string> labels`.
  - Moved `etag` from `RunInstanceSpec` to `RunInstanceObservedState.etag` and updated `spec_dislike_etag.txt`.
  - Enforced `+required` on `templates` by switching `Sandboxes` to `*SandboxConfigurationWithRequired`.
  - Modeled `policy` in `.spec.binaryAuthorization` as `policyRef` (`*binaryauthorizationv1alpha1.BinaryAuthorizationPlatformPolicyRef`) via `RunInstance_BinaryAuthorization` and dedicated mapper.
  - Enforced proto-required fields on unshared struct `SandboxTemplate` (`name`, `image`, and `volumeMounts`).
  - Enforced proto-required fields for `RunInstance` using `WithRequired` structs (`ContainerWithRequired`, `VolumeWithRequired`, `EnvVarWithRequired`, `SecretKeySelectorWithRequired`, `SecretVolumeSourceWithRequired`, `VersionToPathWithRequired`) to isolate `RunInstance` without impacting `RunWorkerPool`.
- **Impact**: All apichecks, identity conformance tests, CRD diffs, and existing direct controller/fuzzer tests for `run` pass cleanly.

### [2026-12-11] Greenfield RunInstance MockGCP Implementation and Alignment
- **Context**: Implemented Phase 3 (MockGCP and Alignment) for `RunInstance` (`google.cloud.run.v2.Instance`).
- **Decisions & Implementation**:
  - Downloaded `instance.proto`, `container_status.proto`, and `sandbox.proto` for Cloud Run v2 and placed them under `mockgcp/apis/mockgcp/cloud/run/v2/`.
  - Registered `apis/mockgcp/cloud/run/v2/*.proto` in `mockgcp/Makefile` and generated Go gRPC / protobuf stubs.
  - Implemented `instancesServer` in `mockgcp/mockrun/instance.go` supporting `GetInstance`, `CreateInstance`, `UpdateInstance`, and `DeleteInstance` with long-running operations.
  - Omitted `description` from stored mock instance and update handling because Cloud Run Instance does not persist `description`.
  - Incremented `generation` on `UpdateInstance` when container changes occur, and set `observedGeneration` appropriately across operations.
  - Registered `pb.RegisterInstancesServer` and `pb.RegisterInstancesHandler` in `mockgcp/mockrun/service.go`.
  - Added `RunInstance` to supported MockGCP types in `config/tests/samples/create/harness.go`.
  - Updated normalizers in `mockgcp/mockrun/normalize.go` and `golden_alignment_test.go` to handle dynamic elapsed times and retry interval messages.
  - Generated and verified `_http_mock.log` for both `runinstance-minimal` and `runinstance-maximal` fixtures.
  - Verified `TestGoldenLogAlignment` and `./dev/ci/presubmits/tests-e2e-fixtures-suite run` pass with zero errors.

### [2026-12-14] TF Field: Add template.volumes.gcs to RunService
- **Context**: Adding support for `spec.template.volumes[].gcs` on `RunService` (`run.cnrm.cloud.google.com/v1beta1`) managed by the Terraform-default controller (`google_cloud_run_v2_service`).
- **Decisions & Implementation**:
  - Patched vendored TPG Beta (`third_party/github.com/hashicorp/terraform-provider-google-beta/google-beta/services/cloudrunv2/resource_cloud_run_v2_service.go`) to add `gcs` under `volumes` schema with subfields `bucket` (required string), `read_only` (optional bool), and `mount_options` (optional string list).
  - Implemented `flattenCloudRunV2ServiceTemplateVolumesGcs` and `expandCloudRunV2ServiceTemplateVolumesGcs` helpers; ensured nil/empty slices are returned when blocks are absent to avoid spurious diffs.
  - Configured `template.volumes.gcs.bucket` resource reference to `StorageBucket` (`storage.cnrm.cloud.google.com/v1beta1`) with `bucketRef` key in `config/servicemappings/run.yaml`.
  - Removed `RunService` from `ShouldTestRereconiliation` exclusions in `tests/e2e/ratcheting.go`.
  - Regenerated CRD manifests and docs (`make manifests` and `make resource-docs`).
  - Added `runservicegcs` fixture requiring `executionEnvironment: EXECUTION_ENVIRONMENT_GEN2` for GCS FUSE mounting, tested in-place mutation of `readOnly` and `mountOptions` in `update.yaml`, and recorded live GCP traffic with `RECORD_AUDIT_PROBE=1`.
  - Verified MockGCP alignment and passing presubmits across all 26 fixtures for `run`.

### [2026-12-16] TF Field: Add template.template.nodeSelector, template.template.gpuZonalRedundancyDisabled to RunJob
- **Context**: Adding support for `spec.template.template.nodeSelector` and `spec.template.template.gpuZonalRedundancyDisabled` on `RunJob` (`run.cnrm.cloud.google.com/v1beta1`), which is a dual-controller resource (`DefaultController: Terraform`, `SupportedControllers: [Direct, Terraform]`).
- **Decisions & Implementation**:
  - Patched vendored TPG Beta (`third_party/github.com/hashicorp/terraform-provider-google-beta/google-beta/services/cloudrunv2/resource_cloud_run_v2_job.go`) to add `gpu_zonal_redundancy_disabled` (optional boolean) and `node_selector` (optional list with `accelerator` string) under `template.template` schema.
  - Implemented `flattenCloudRunV2JobTemplateTemplateNodeSelector` and `flattenCloudRunV2JobTemplateTemplateGpuZonalRedundancyDisabled` along with expander functions; ensured nil is returned when accelerator is empty/unset to avoid spurious diffs on upgrade.
  - Aligned Direct controller: uncommented `NodeSelector` and `GpuZonalRedundancyDisabled` in `apis/run/v1beta1/runjob_types.go`, generated types and mappers via `apis/run/generate.sh`, removed from `runjob_fuzzer.go`'s `Unimplemented_NotYetTriaged`, and verified round-trip fuzzer with `TestFocusedMappers/RunJob`.
  - Regenerated CRD manifests and docs (`make manifests` and `make resource-docs`).
  - Added `runjobgpu` fixture with `create.yaml` and `update.yaml` exercising GPU accelerator (`nvidia-l4`), `gpuZonalRedundancyDisabled: true`, and container limits; recorded authentic real GCP golden logs (`_http.log`) and audit probe (`_audit_probe.log`) using `RECORD_AUDIT_PROBE=1 hack/record-gcp`.
  - Aligned MockGCP via `hack/compare-mock` and verified 100% pass across all 28 `run` fixtures via `dev/ci/presubmits/tests-e2e-fixtures-suite run` and `TestGoldenLogAlignment`.

### [2026-12-17] TF Field: Add iapEnabled to RunService
- **Context**: Adding support for `spec.iapEnabled` on `RunService` (`run.cnrm.cloud.google.com/v1beta1`) managed by the Terraform-default controller (`google_cloud_run_v2_service`).
- **Decisions & Implementation**:
  - Patched vendored TPG Beta `third_party/github.com/hashicorp/terraform-provider-google-beta/google-beta/services/cloudrunv2/resource_cloud_run_v2_service.go` to add `iap_enabled` (optional boolean) to the schema, along with corresponding expander and flattener functions.
  - Added protobuf patch to `mockgcp/apply-proto-patches.sh` and updated `mockgcp/generated/mockgcp/cloud/run/v2/service.pb.go` and `mockgcp/mockrun/services.go` to support `iapEnabled` handling and field-mask propagation for update operations.
  - Regenerated CRD manifests (`make manifests`) and resource documentation (`make resource-docs`).
  - Added unit test suites in `third_party/github.com/hashicorp/terraform-provider-google-beta/google-beta/services/cloudrunv2/resource_cloud_run_v2_service_iap_test.go`, `pkg/krmtotf/runservice_iap_test.go`, and `mockgcp/mockrun/services_test.go`.
  - Created test fixtures `runserviceiapenabled` and `runserviceiapenabledtoggle`, verifying both create/update with `iapEnabled: true` and updating from `true` to `false`.
  - Recorded live GCP traffic against project `cnrm-barni-4` with `RECORD_AUDIT_PROBE=1 hack/record-gcp` capturing `_http.log` and `_audit_probe.log`, committed the baseline, and verified alignment with MockGCP via `hack/compare-mock`.
  - Ran and verified all 29 tests in the full run service fixture presubmit suite (`dev/ci/presubmits/tests-e2e-fixtures-suite run`).





