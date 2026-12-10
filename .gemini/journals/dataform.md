### [2026-06-03] Implement direct types for DataformFolder
- **Context**: Implementing initial KRM types, CRD, and IdentityV2 for `DataformFolder` (v1alpha1).
- **Problem**: The proto package `google.cloud.dataform.v1beta1` has no `Folder` message, causing `generate-types` to fail.
- **Solution**: We created a custom protobuf definition for `Folder` in a new `overlay.proto` file and appended it to the local `dataform.proto` under `.build/third_party/googleapis` before compiling the protocol buffer descriptor. This allowed KCC's code generator to parse the custom proto and auto-scaffold all the KRM types, deepcopy logic, and mappers.
- **Impact**: Enables smooth scaffolding for any GCP resources where the corresponding proto files do not exist or are outdated in the pinned `googleapis` submodule, by defining them locally and updating the compiled descriptor.

### [2026-07-06] Implement direct types for DataformTeamFolder
- **Context**: Implementing initial KRM types, CRD, and IdentityV2 for `DataformTeamFolder` (v1alpha1).
- **Problem**: Finding the correct proto file definition for `TeamFolder` since the Google APIs SHA pinned in older resource implementations (`cdc919ff596e263f2cc55a9780d2f74633da1ced`) didn't contain `TeamFolder` or `teamFolders` messages in `v1beta1`, but it is fully defined in the `google.cloud.dataform.v1` package of more recent Google APIs master branches.
- **Solution**: We targeted the `google.cloud.dataform.v1` proto service directly inside `apis/dataform/v1alpha1/generate.sh` and scaffolded the KRM types using the direct stable v1 proto fields, bypassing the old beta1 package limitation for `TeamFolder`.
- **Impact**: Enables clean scaffolding and future direct-controller implementation for DataformTeamFolder under the direct approach.

### [2026-10-29] DataformReleaseConfig oneof mapper and external-only compilation result
- **Context**: Triaging judgement queue and finalizing direct KRM types and identity for `DataformReleaseConfig`.
- **Problem**: `NotebookRuntimeOptions.gcs_output_bucket` is part of a proto `oneof execution_sink`. Converting it to `GCSOutputBucketRef *storagev1beta1.StorageBucketRef` caused `generate-mapper` to emit direct field assignment `out.GcsOutputBucket = ...`, which fails to compile because protobuf oneof variants require setting the interface wrapper struct `out.ExecutionSink = &pb.NotebookRuntimeOptions_GcsOutputBucket{...}`.
- **Solution**: Implemented handwritten mappers for `NotebookRuntimeOptions` in `pkg/controller/direct/dataform/dataformreleaseconfig_mapper.go`. `generate-mapper` detects existing mapping functions in the package and automatically skips generating duplicates in `mapper.generated.go`. Also defined an external-only reference and IdentityV2 for `DataformCompilationResultRef` (`dataform.googleapis.com/CompilationResult`) since KCC does not have a CRD for compilation results.
- **Impact**: Resolves mapper generation compilation issues for oneof reference fields and provides external-only reference support for DataformCompilationResult.

### [2026-11-03] DataformReleaseConfig direct controller, immutable codeCompilationConfig, and automatic release restrictions
- **Context**: Implementing direct controller, fuzzer, and real-GCP E2E fixtures for `DataformReleaseConfig`.
- **Problem**:
  1. `codeCompilationConfig` is immutable in the GCP Dataform API (`Request update_mask contains immutable fields: [code_compilation_config]`), so updating `codeCompilationConfig` in `update.yaml` causes a 400 Bad Request error.
  2. Setting `cronSchedule` on a first-party DataformRepository (without `gitRemoteSettings`) fails with `Automatic release is not supported in first-party repositories that enabled strictActAsChecks`.
- **Solution**:
  1. In `update.yaml`, keep `codeCompilationConfig` unchanged from `create.yaml` and update only mutable fields (`gitCommitish`, `cronSchedule`, `timeZone`, `disabled`).
  2. In `dataformreleaseconfig-maximal`, configure `gitRemoteSettings` on the parent `DataformRepository` in `dependencies.yaml`, which satisfies `strictActAsChecks` and allows `cronSchedule` updates.
- **Impact**: Enables successful recording and verification of real-GCP E2E fixtures for `DataformReleaseConfig` across both minimal and maximal configurations.

### [2026-11-04] Implement direct controller and E2E fixtures for DataformWorkflowConfig
- **Context**: Greenfield Step 2 implementation of direct controller, E2E fixtures, and fuzzer for `DataformWorkflowConfig`.
- **Learnings & API Quirks**:
  1. `serviceAccountRef`: GCP Dataform enforces strict act-as checks (`Service account must be set when strict act as checks are enabled`), requiring `invocationConfig.serviceAccountRef` on creation. In addition, `*refs.IAMServiceAccountRef` in `pkg/controller/direct/common/greenfield.go`'s `greenfieldRefNormalizer` needed explicit resolution so that referencing an `IAMServiceAccount` by `name` is resolved to its email address.
  2. Immutable Fields: GCP Dataform returns `400 Bad Request` (`Request update_mask contains immutable fields: [invocation_config]`) if `invocationConfig` is included in the PATCH updateMask. `invocationConfig` is immutable after creation and cannot be updated in-place. Mutable fields are `cronSchedule`, `timeZone`, and `disabled`.
  3. Hierarchy: `DataformWorkflowConfig` is scoped under `DataformRepository` (via `spec.parentRef`) and requires `spec.releaseConfigRef` pointing to a `DataformReleaseConfig`. Both parent resources must be created and ready as dependencies before creating `DataformWorkflowConfig`.

### [2026-11-29] Finalize direct types and identity for DataformWorkspace
- **Context**: Triaged judgement queue and finalized direct KRM types, identity, and references for `DataformWorkspace` (v1alpha1).
- **Learnings & API Quirks**:
  1. Single Parent Hierarchy: `DataformWorkspace` has proto pattern `projects/{project}/locations/{location}/repositories/{repository}/workspaces/{workspace}`. Following the single-parent hierarchy rule (`go/kcc-oneparent`), the resource models its parent as a single required, immutable `spec.parentRef (*dataformv1beta1.DataformRepositoryRef)`, removing `spec.projectRef` and `spec.location`.
  2. Identity & Normalization: `controllerbuilder generate-identity` resolves `spec.parentRef` and sets the identity template matching the proto pattern. The direct controller `AdapterForObject` normalizes greenfield references before obtaining identity.
  3. Immutability: Workspaces in the Dataform API cannot be updated via an Update RPC; steady-state reconciliation verifies that attempted updates report diffs appropriately.

### [2026-11-29] Implement direct controller, E2E fixtures, and fuzzer for DataformWorkspace
- **Context**: Greenfield Step 2 implementation of direct controller, E2E fixtures, and fuzzer for `DataformWorkspace`.
- **Learnings & API Quirks**:
  1. Proto Overlay: Pinned googleapis commit in `apis/git.versions` lacks `Workspace.disable_moves`, which real GCP returns in Create and Get responses. Added dataform v1 proto overlay to `mockgcp/apis/google/cloud/dataform/v1/` and registered it in `dev/tools/controllerbuilder/generate-proto.sh` so `.build/googleapis.pb` includes `disable_moves`, resolving V7 validation during E2E record.
  2. Immutability: Dataform Workspace does not support Update in the GCP API (no UpdateWorkspace RPC). Minimal and maximal test fixtures contain `create.yaml` and `dependencies.yaml` without `update.yaml`. Controller diff reporting correctly rejects any mutation attempts while permitting no-op re-reconciliation.
  3. Fixtures & Verification: Minimal and maximal fixtures successfully recorded against real GCP with `RECORD_AUDIT_PROBE=1 ./hack/record-gcp`, passing all 7/7 HTTP lifecycle validations. Fuzzer verified with `TestFocusedMappers`.

### [2026-11-29] Implement MockGCP and Alignment for DataformWorkspace
- **Context**: Greenfield Step 3 implementation of MockGCP service handler and HTTP log alignment for `DataformWorkspace`.
- **Learnings & API Quirks**:
  1. Proto Integration: Updated `mockgcp/apply-proto-patches.sh` to copy the `apis/google/cloud/dataform/v1/*` proto overlay containing `Workspace.disable_moves`, `PrivateResourceMetadata`, and `TeamFolder` into third_party/googleapis before compilation, and updated `mockgcp/Makefile` to reference the overlay.
  2. Mock Implementation: Implemented `GetWorkspace`, `CreateWorkspace`, `DeleteWorkspace`, and `ListWorkspaces` in `mockgcp/mockdataform/workspace.go`. Enforced parent repository existence validation (returning 404 with standard message format), defaulted `disableMoves` to `false` when unspecified, populated output-only `privateResourceMetadata.userScoped = true`, and deterministic `internalMetadata` matching real-GCP observedState.
  3. Harness Support: Added `DataformWorkspace` to the mock-supported kinds list in `config/tests/samples/create/harness.go`. Generated `_http_mock.log` files with zero diffs across all target CRUD requests, passing `TestGoldenLogAlignment` and presubmit test suites.

### [2026-12-08] Prepopulate direct types, identity, and judgement queue for DataformConfig
- **Context**: Greenfield Step 1a prepopulation of initial direct KRM types, identity, and judgement queue for `DataformConfig` (v1alpha1).
- **Details**:
  1. Configured `apis/dataform/generate.sh` to include `DataformConfig:Config` in `generate-types` (with `--prepopulate-resource`) and `generate-identity`.
  2. Mechanically generated `dataformconfig_types.go`, `dataformconfig_identity.generated.go`, `dataformconfig_reference.generated.go`, `dataformconfig_identity_generated_test.go`, CRD YAML, and open entries in `apis/dataform/judgement_queue.yaml` (`untriaged-bulk-generation`).
  3. Added `DataformConfig` to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle` in strict alphabetical order.
  4. Updated `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` for untriaged alpha fields.

### [2026-12-08] Finalize direct types and identity for DataformConfig
- **Context**: Greenfield Step 1b triage of `judgement_queue.yaml` and finalization of direct KRM types and identity for `DataformConfig` (v1alpha1).
- **Learnings & API Quirks**:
  1. Parent & Location: `DataformConfig` has resource pattern `projects/{project}/locations/{location}/config`. Triaged `location-or-parent-ref` by inlining `*parent.ProjectAndLocationRef`, which preserves `.spec.projectRef` and `.spec.location` on the CRD while leveraging common parent semantics.
  2. Reference Types: `default_kms_key_name` references a Cloud KMS key (`cloudkms.googleapis.com/CryptoKey`). Modelled as `DefaultKMSKeyNameRef *kmsv1beta1.KMSCryptoKeyRef` with json key `defaultKMSKeyNameRef`.
  3. REST Documentation Link: REST documentation for Dataform location config methods is hosted under `projects.locations/updateConfig` and `projects.locations/getConfig`. Updated resource-docs source link to `https://cloud.google.com/dataform/reference/rest/v1/projects.locations/updateConfig`.

### [2026-12-08] Implement direct controller, E2E fixtures, and fuzzer for DataformConfig
- **Context**: Greenfield Step 2 implementation of direct controller, fuzzer, and real-GCP E2E fixtures for `DataformConfig` (v1alpha1).
- **Learnings & API Quirks**:
  1. Singleton Location Config: `DataformConfig` is a regional singleton resource with pattern `projects/{project}/locations/{location}/config`. `GetConfig` returns 200 OK even on unconfigured locations with an empty KMS key and default metadata (`internalMetadata: "{}"`). The direct controller generated via `controllerbuilder generate-controller --prepopulate-resource` treats this resource as a singleton: `Find` fetches the config, and `Create`/`Update` both perform `UpdateConfig` with field masks.
  2. Non-Deletable Resource: In GCP Dataform, `config` cannot be deleted (`DeleteConfig` does not exist). `Delete` in the direct controller removes the finalizer without deleting the GCP resource. Added `DataformConfig` to `IsNonDeletable()` in `pkg/test/httplogreport/fixture/loader.go` so HTTP lifecycle validation V4 passes cleanly without requiring a `DELETE` RPC.
  3. CMEK & IAM Dependencies: In maximal fixture, `defaultKMSKeyNameRef` requires the Dataform service agent (`serviceAccount:service-${projectNumber}@gcp-sa-dataform.iam.gserviceaccount.com`) to have `roles/cloudkms.cryptoKeyEncrypterDecrypter` on the KMS key. To avoid test collisions across fixtures on the same GCP project, minimal uses `us-central1` (default empty KMS key) while maximal uses `us-east4` with key updating from `df-key1-${uniqueId}` to `df-key2-${uniqueId}`.




