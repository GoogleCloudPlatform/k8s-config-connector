
### [2026-05-26] Direct Types for CloudBuildConnection: Reference Overrides and Skipped Types
- **Context**: Scaffolding direct types for `CloudBuildConnection:Connection` (v1alpha1).
- **Problem**: 
  1. The proto definition for `Connection` includes multiple nested configuration structures (e.g., `BitbucketCloudConfig`, `GitHubEnterpriseConfig`) containing `webhook_secret_secret_version` and similar fields that map to `SecretManagerSecretVersion`. These require `refsv1beta1.SecretManagerSecretVersionRef`.
  2. The proto definition for `InstallationState` only contains output fields, meaning the generator only creates `InstallationStateObservedState` and skips `InstallationState` entirely.
- **Solution**: 
  1. Copied the nested configuration structs from `types.generated.go` into `connection_types.go` and explicitly overridden the fields to use `*refsv1beta1.SecretManagerSecretVersionRef` (and `json:"...Ref,omitempty"`). Reran `make generate` to prune the string-typed structs from `types.generated.go`.
  2. Used `*InstallationStateObservedState` directly in `CloudBuildConnectionObservedState` within `connection_types.go`.
  3. Added the skipped `*ObservedState` corresponding structs to `connection_types.go` as overriding a base type forces the prune-types script to skip its `ObservedState` generation as well.
- **Impact**: Future agents implementing resources with nested references should know they need to manually copy the structs to `<kind>_types.go`, override the reference fields with `ref` structs, AND also provide the `ObservedState` structs for those overridden types to ensure everything compiles correctly.

### [2026-11-17] Prepopulate Direct Types, Identity, and Judgement Queue for CloudBuildBuild
- **Context**: Greenfield Step 1a prepopulation for `CloudBuildBuild:Build` (`cloudbuild.cnrm.cloud.google.com/v1alpha1`).
- **Learnings & Decisions**:
  1. `Build` in `google.devtools.cloudbuild.v1` defines `CreateBuild` without `UpdateBuild` (one-shot execution), requiring `--allow-non-declarative` in `controllerbuilder generate-types`.
  2. `google.devtools.cloudbuild.v1.Build` declares two resource patterns: `projects/{project}/builds/{build}` and `projects/{project}/locations/{location}/builds/{build}`. Following CAI (`cloudassetinventory_names.jsonl`) and modern regional URL conventions, explicitly locked in `--pattern CloudBuildBuild=projects/{project}/locations/{location}/builds/{build}` in `generate-identity`.
  3. Added `CloudBuildBuild` to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
  4. Ran `apis/cloudbuild/generate.sh` and confirmed pure mechanical output and idempotency. Recorded expected untriaged missing fields and non-representable refs in `tests/apichecks` exceptions via golden update.

### [2026-11-17] Triage Judgement Queue and Finalize Direct Types for CloudBuildBuild
- **Context**: Greenfield Step 1b judgement queue triage and type finalization for `CloudBuildBuild:Build` (`cloudbuild.cnrm.cloud.google.com/v1alpha1`).
- **Learnings & Decisions**:
  1. **Server-Generated ID & Parent Ref**: Cloud Build assigns build IDs on creation (`Build.id` and `Build.name` are output-only, and `CreateBuildRequest` has no ID parameter). Added server-generated ID comment to `spec.resourceID` so `generate-identity` emits `_ identity.ServerGeneratedIdentity = &CloudBuildBuildIdentity{}`. Replaced `projectRef` with inlined `*parent.ProjectAndLocationRef`.
  2. **Nested Reference Overrides**: Converted `logsBucket` to `*storagev1beta1.StorageBucketRef`, `serviceAccount` to `*refsv1beta1.IAMServiceAccountRef`, `options.pool.name` to `*cloudbuildv1beta1.CloudBuildWorkerPoolRef`, `secrets[].kmsKeyName` and `availableSecrets.inline[].kmsKeyName` to `*kmsv1beta1.KMSCryptoKeyRef`, `availableSecrets.secretManager[].versionName` and `gitConfig.http.proxySecretVersionName` to `*secretmanagerv1beta1.SecretManagerSecretVersionRef`, and `artifacts.goModules[].repositoryProjectID` to `*refsv1beta1.ProjectRef`.
  3. **Forked Spec Structs to Prevent Status Ref Leak**: `Source` (`StorageSource`, `RepoSource`, `StorageSourceManifest`) is shared between `Spec.Source` and `Status.ObservedState.SourceProvenance`. Forked the spec structs as `Build_Source`, `Build_StorageSource`, `Build_RepoSource`, and `Build_StorageSourceManifest` with Ref types in `cloudbuildbuild_types.go`, leaving unreferenced scalar versions in `types.generated.go` for status so `TestNoRefsInStatus` passes.
  4. **Oneof Reference Support in Mapper Generator**: `dependencies[].gitSource.repository.developerConnect` is inside a proto oneof (`repotype`). When mapped to `DeveloperConnectRef`, `mappergenerator.go` previously generated field assignment directly on the struct instead of instantiating the oneof wrapper struct `&pb.Dependency_GitSourceRepository_DeveloperConnect{...}`. Updated `mappergenerator.go` to wrap oneof references.

### [2026-11-18] Direct Controller, E2E Fixtures, and Fuzzer for CloudBuildBuild
- **Context**: Greenfield Step 2 direct controller, fuzzer, and E2E fixtures recorded against real GCP for `CloudBuildBuild:Build` (`cloudbuild.cnrm.cloud.google.com/v1alpha1`).
- **Learnings & Decisions**:
  1. **gRPC Protocol and Regional Endpoints**: Cloud Build `Build` operations use regional endpoints (`${location}-cloudbuild.googleapis.com:443`). The GAPIC REST client has path generation limitations with `CreateBuildRequest` for regional endpoints, so `gcp.NewClient` with `m.config.GRPCClientOptions()` is used.
  2. **User-Agent Sanitization**: The Cloud Build API gateway crashes with HTTP 500 / gRPC Internal when the `User-Agent` contains duplicate `kcc/` product prefixes (specifically `kcc/... kcc/controller-manager/...`). Sanitizing `config.UserAgent` by replacing `kcc/controller-manager` with `controller-manager` resolves the server-side error while preserving attribution.
  3. **Non-Deletable GCP Resource**: Cloud Build builds cannot be deleted via the GCP API (no `DeleteBuild` RPC). The controller safely removes the finalizer without attempting a delete, and `CloudBuildBuild` is marked as non-deletable in `pkg/test/httplogreport/fixture/loader.go`.
  4. BuildStepOutputs Byte Formatting: When steps produce no builder output, Cloud Build returns empty byte slices `[]byte{}` in `build_step_outputs`. Because `[][]byte` serializes in JSON as `[""]`, kube-apiserver OpenAPI schema validation rejects empty strings for `format: byte`. Added `cleanBuildStatus` in the controller to drop empty byte slices from `status.ObservedState.Results.BuildStepOutputs`.
  5. Operation ID Extraction in E2E Harness: Cloud Build long-running operations use the format `operations/build/{project}/{operationId}`. Previously, the test harness treated `build` as the operation ID, replacing the word `build` with `${operationID}` throughout proto @types and endpoints. Updated `replacements.go` and `httplog.go` to ignore `build` as an ID and extract the true operation ID token.

  ### [2026-12-09] Prepopulate Direct Types, Identity, and Judgement Queue for CloudBuildRepository
  - **Context**: Greenfield Step 1a prepopulation for `CloudBuildRepository:Repository` (`cloudbuild.cnrm.cloud.google.com/v1alpha1`).
  - **Learnings & Decisions**:
  1. `Repository` in `google.devtools.cloudbuild.v2` defines bulk RPC `BatchCreateRepositories`, causing controllerbuilder to detect it as non-declarative. Added `--allow-non-declarative` to `controllerbuilder generate-types` in `apis/cloudbuild/generate.sh`.
  2. `Repository` defines a single canonical resource pattern (`projects/{project}/locations/{location}/connections/{connection}/repositories/{repository}`) with style `DECLARATIVE_FRIENDLY` matching CAIS. Generated deterministic `IdentityV2` and `refs.Ref` using `generate-identity`.
  3. Renamed legacy `apis/cloudbuild/v1beta1/repository_reference.go` to `cloudbuildrepository_reference.go` to adhere to `TestDirectResourceFileNaming` conventions now that `CloudBuildRepository` is a recognized CRD kind, which also cleaned up its entry in `tests/apichecks/testdata/exceptions/naming_violations.txt`.
  4. Added `CloudBuildRepository` to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
  5. Kept all generated files pure mechanical output with open triage entries in `apis/cloudbuild/judgement_queue.yaml` for Step 1b.

### [2026-12-10] Triage Judgement Queue and Finalize Direct Types for CloudBuildRepository
- **Context**: Greenfield Step 1b judgement queue triage and type finalization for `CloudBuildRepository:Repository` (`cloudbuild.cnrm.cloud.google.com/v1alpha1`).
- **Learnings & Decisions**:
  1. **Child Resource Hierarchy Modeling**: `CloudBuildRepository` is parented under `CloudBuildConnection` (`projects/{project}/locations/{location}/connections/{connection}/repositories/{repository}`). Following Case B in `PARENT_AND_IDENTITY.md`, modelled its parent as single required, immutable `spec.parentRef` (`*CloudBuildConnectionRef`), eliminating `projectRef`, `location`, and guessed `connectionRef`. Running `controllerbuilder generate-identity` generated the canonical identity resolution from `spec.parentRef` and `spec.resourceID`.
  2. **Etag In Spec**: Removed `etag` from `CloudBuildRepositorySpec` and added it to `CloudBuildRepositoryObservedState`, updating `mapper.generated.go` and removing the exception from `spec_dislike_etag.txt`.
  3. **Documentation URL**: Updated the resource doc link to valid REST reference `https://cloud.google.com/build/docs/api/reference/rest/v2/projects.locations.connections.repositories` and removed the `+kcc:guess=source-link` marker.
  4. **Judgement Queue Triage**: Resolved all 6 open entries for `CloudBuildRepository` in `apis/cloudbuild/judgement_queue.yaml`.
  5. **Golden Exceptions**: Re-recorded `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` and `spec_dislike_etag.txt` keeping only changes for `CloudBuildRepository`.

### [2026-12-10] Direct Controller, E2E Fixtures, and Fuzzer for CloudBuildRepository
- **Context**: Greenfield Step 2 direct controller, fuzzer, and E2E fixtures for `CloudBuildRepository:Repository` (`cloudbuild.cnrm.cloud.google.com/v1alpha1`).
- **Learnings & Decisions**:
  1. **Deterministic Controller & Fuzzer Generation**: Autogenerated the controller (`pkg/controller/direct/cloudbuild/cloudbuildrepository_controller.go`) and round-trip fuzzer (`pkg/controller/direct/cloudbuild/cloudbuildrepository_fuzzer.generated.go`) using one-shot `controllerbuilder generate-controller` and `generate-fuzzer --prepopulate-resource`. Updated `pkg/controller/resourceconfig/static_config.go` via `generate_static_config.py`.
  2. **Immutable Resource / No Update RPC**: Cloud Build v2 `RepositoryManager` API defines `CreateRepository`, `GetRepository`, `ListRepositories`, and `DeleteRepository`, but has no `UpdateRepository` RPC. In `Update()`, the controller detects spec diffs via `CompareGreenfieldSpec` and returns an unsupported update error, while refreshing status and `status.externalRef` on re-reconciliation when no spec diff exists. Per Greenfield testing guidelines, `update.yaml` is omitted from both minimal and maximal fixtures for resources without an update RPC.
  3. **Global GAPIC REST Client Endpoint**: Aligned the client construction with `CloudBuildConnection` by removing regional endpoint formatting (`%s-cloudbuild.googleapis.com:443`) in favor of standard `m.config.RESTClientOptions()`. This ensures consistent communication against `cloudbuild.googleapis.com`, which is also the host expected by MockGCP.
  4. **Export Support**: Implemented `Export()` by setting `parentRef` (`CloudBuildConnectionRef`) from the connection identity, setting `resourceID` to `a.id.Repository`, and naming the unstructured object `a.id.Repository`.
  5. **Real GCP Pre-Authenticated Connection & Golden Recording**: A parent `CloudBuildConnection` must reach `installation_state: COMPLETE` before a child `Repository` can be created. The E2E test fixtures reference a pre-authenticated GitHub connection (`projects/${projectId}/locations/us-central1/connections/kcc-e2e-test-conn`) in `installation_state: COMPLETE` with linkable repository `https://github.com/barney-s/kcc-e2e-cloudbuild-test.git` via `parentRef.external`. Both minimal and maximal fixtures record authentic real GCP traffic, audit probe markers (`_audit_probe.log`), and achieve `Ready: True` (`reason: UpToDate`).

### [2026-12-13] MockGCP and Alignment for CloudBuildRepository
- **Context**: Greenfield Step 3 MockGCP implementation and golden log alignment for `CloudBuildRepository:Repository` (`cloudbuild.cnrm.cloud.google.com/v1alpha1`).
- **Learnings & Decisions**:
  1. **Shared RepositoryManagerServer**: Cloud Build v2 `RepositoryManagerServer` was partially implemented in `mockgcp/mockcloudbuild/cloudbuildconnection.go` for `CloudBuildConnection`. Implemented `GetRepository`, `CreateRepository`, `DeleteRepository`, and `ListRepositories` in `mockgcp/mockcloudbuild/cloudbuildrepository.go` on `*CloudBuildConnectionServer`.
  2. **Location Parent for Operations**: Cloud Build v2 long-running operations for repositories are namespaced under location parent (`projects/{project}/locations/{location}/operations/{operationId}`). Used `name.LocationParent()` as the LRO parent in `CreateRepository` and `DeleteRepository`.
  3. **Weak Etag and Timestamps**: Populated `createTime`, `updateTime`, and computed weak etag using `fields.ComputeWeakEtag(obj)`.
  4. **Harness Whitelist**: Added `CloudBuildRepository` to `config/tests/samples/create/harness.go` under MockGCP supported kinds.
  5. **Zero Discrepancies**: Both `cloudbuildrepository-minimal` and `cloudbuildrepository-maximal` generated `_http_mock.log` matching authentic real GCP golden logs with 0 diff on `TestGoldenLogAlignment` and full re-reconciliation pass.





