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


