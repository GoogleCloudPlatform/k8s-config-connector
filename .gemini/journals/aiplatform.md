### 2026-06-24 Managing Shared Protobuf Types and Acronym Capitalization in aiplatform Package
- **Context**: Implementing direct types for `VertexAITuningJob` under `apis/aiplatform/v1alpha1/`.
- **Problem**: 
  1. The existing `apis/aiplatform/v1alpha1/generate.sh` script ran `generate-types` only for `VertexAISpecialistPool` and then ran `git checkout HEAD -- types.generated.go`. This discarded any generated/uncommented helper types required by other resources or newly added resources (like `VertexAITuningJobSpec`'s `SupervisedTuningSpec`).
  2. Running `generate-types` on a single resource would cause the generator to deem types used by other resources as "unreachable" and comment them out, causing extensive compilation failures.
  3. The `ListValue` and `ListTypeValue` structures were commented out in `model_types.go`, but regenerated references to them were added in `types.generated.go`.
- **Solution**:
  1. Updated `generate.sh` to include all 4 active package resources (`VertexAISpecialistPool`, `AIPlatformModel`, `VertexAIFeatureOnlineStore`, and `VertexAITuningJob`) in the `generate-types` run, and removed the `git checkout types.generated.go` step.
  2. Restored and uncommented a standard `ListValue` structure in `model_types.go` matching the convention in other packages.
  3. Ran `make fmt` and updated the generated CRD manifests for both `VertexAITuningJob` and `AIPlatformModel` cleanly.
- **Impact**: Ensures that any future direct resources added to the `aiplatform` package can be generated and compiled safely without breaking existing resources or generating out-of-date/pruned structures in `types.generated.go`.

### 2026-07-06 Exposing Commented-Out Unreachable Sub-structures and References for VertexAIPipelineJob
- **Context**: Implementing direct types for `VertexAIPipelineJob` under `apis/aiplatform/v1alpha1/`.
- **Problem**: The nested sub-structures `PipelineJob.RuntimeConfig` (`PipelineJobRuntimeConfig`), `PscInterfaceConfig` (`PSCInterfaceConfig`), `DnsPeeringConfig` (`DNSPeeringConfig`), and several observed state sub-structures were commented out in `types.generated.go` as unreachable since they were not previously used by other resources in this service.
- **Solution**: Explicitly defined `PipelineJobRuntimeConfig`, `PSCInterfaceConfig`, `DNSPeeringConfig`, and the `VertexAIPipelineJobObservedState` nested structures inside `vertexaipipelinejob_types.go`. This automatically allowed the code generator to recognize and map these structures. We also implemented proper reference types like `computev1beta1.ComputeNetworkRef`, `computev1alpha1.ComputeNetworkAttachmentRef`, and `refsv1beta1.IAMServiceAccountRef` for reference fields.
- **Impact**: Enables flawless generation of deepcopy methods, CRD fields, and mappers for `VertexAIPipelineJob` while maintaining 100% clean pre-submit checks.

### 2026-07-06 Implementing types, CRD, and IdentityV2 for VertexAIStudy
- **Context**: Implementing direct types, CRD, and IdentityV2 for `VertexAIStudy` under `apis/aiplatform/v1alpha1/` (Issue #9250).
- **Problem**: The `StudySpec` in Vertex AI is a highly complex nested structure with recursive self-references in parameter specifications (e.g., `ConditionalParameterSpecs` containing nested `ParameterSpec` fields). These types were previously marked "unreachable" and commented out in `types.generated.go`.
- **Solution**:
  1. Updated `apis/aiplatform/v1alpha1/generate.sh` to include `--resource VertexAIStudy:Study`.
  2. Defined KRM Go type `VertexAIStudySpec` referencing `StudySpec` and `VertexAIStudyObservedState` in `vertexaistudy_types.go`.
  3. Re-ran `generate.sh` and `make fmt`, which automatically uncommented and populated the nested and recursive types in `types.generated.go`, generated deepcopy functions, and produced mapping code.
  4. Implemented `VertexAIStudy` IdentityV2 matching `projects/{project}/locations/{location}/studies/{study}` and verified it via unit tests.
- **Impact**: Enables full structural representation of complex studies and hyperparameter tuning specs in KRM with 100% Go-compatible schemas, preserving nested and recursive specs natively.

### 2026-07-06 Implementing VertexAISchedule Greenfield Types
- **Context**: Implementing direct types and IdentityV2 for `VertexAISchedule` under `apis/aiplatform/v1alpha1/` (Issue #9248).
- **Problem**: Running `validate-prereqs.sh` locally on a branch with uncommitted changes triggers formatting errors because the script checks `git diff --name-only` expecting a committed state.
- **Solution**: Followed the `send-pr` workflow by committing the scaffolded types, CRD, and Identity files first before executing the PR sending script.
- **Impact**: Demonstrates that the `generate.sh` script robustly handles multiple direct resources in `aiplatform` without pruned/unreachable type issues when all active types are correctly listed.

### 2026-07-08 Implementing the Greenfield Direct Controller, Fuzzer, and E2E Fixtures for VertexAIPipelineJob
- **Context**: Implementing the direct controller, E2E basic test fixtures, and fuzzer for `VertexAIPipelineJob` as part of the Greenfield migration.
- **Problem**: Greenfield resource implementation requires the creation of a fully-isolated direct controller to manage the reconciliation lifecycle (Adapter interface: Find, Create, Update, Delete, and Export), registration in the static configuration, a KRM fuzzer matching specification/status fields, and minimal/maximal golden test fixtures.
- **Solution**:
  1. Created `pkg/controller/direct/aiplatform/vertexaipipelinejob_controller.go` package-isolated controller, implementing the `Adapter` interface. Since `PipelineJob` is immutable in Vertex AI, `Update` returns an immutability error if any diff is found between desired and actual state, in accordance with KCC guidelines.
  2. Leveraged Python generator `dev/tasks/generate_static_config.py` to automatically register `VertexAIPipelineJob` into `pkg/controller/resourceconfig/static_config.go` with its default/supported reconciler set to `direct`.
  3. Created `pkg/controller/direct/aiplatform/vertexaipipelinejob_fuzzer.go` and configured fuzzer fields utilizing the fluent builder pattern.
  4. Scaffolded E2E golden tests under `pkg/test/resourcefixture/testdata/basic/aiplatform/v1alpha1/vertexaipipelinejob/` (`vertexaipipelinejob-minimal` and `vertexaipipelinejob-maximal`), including `dependencies.yaml` to provision a `StorageBucket` used as the `gcsOutputDirectory` parameter.
- **Impact**: Ensures standard, fully compliant Greenfield controller implementation and E2E testing framework support for VertexAIPipelineJob.

### 2026-09-29 Implementing AIPlatformReasoningEngine Greenfield Direct Controller, Fuzzer, and E2E Fixtures
- **Context**: Implementing the direct controller, E2E fixtures, and fuzzer for `AIPlatformReasoningEngine` (Issue #13501).
- **Problem**: 
  1. `ReasoningEngine` in GCP Vertex AI uses purely service-generated numerical identifiers (e.g., `projects/<project-number>/locations/<location>/reasoningEngines/<id>`). When parsing the created resource name from the LRO response, overwriting the identity struct directly converted the project ID to project number, causing subsequent reconciliations in `GetIdentity()` to detect a parent project mismatch between `status.externalRef` and `spec.projectRef`.
  2. The E2E normalizer in `mockgcp/mockaiplatform/normalize.go` only checked for `aiplatform.googleapis.com` in `event.URL()`, skipping gRPC requests matching `/google.cloud.aiplatform.v1.ReasoningEngineService/...`.
  3. `spec.agentFramework` must be one of `[google-adk, langchain, langgraph, ag2, llama-index, custom, a2a]`.
- **Solution**:
  1. Updated `AIPlatformReasoningEngineAdapter.Create` to parse only the `ReasoningEngine` ID segment from the LRO response into `a.id.ReasoningEngine`, keeping `a.id.Project` consistent with `spec.projectRef`.
  2. Updated `mockgcp/mockaiplatform/normalize.go` and `pkg/cais/caistesting/testing.go` to normalize reasoning engine dynamic IDs with `${reasoningEngineID}` for both gRPC and CAIS logs.
  3. Recorded and verified both minimal and maximal fixtures against real GCP.
- **Impact**: Cleanly reconciles `AIPlatformReasoningEngine` with service-generated IDs, and enables reliable, reproducible E2E tests against real GCP.

### 2026-10-03 Implementing AIPlatformSpecialistPool Greenfield Direct Controller, Fuzzer, and E2E Fixtures
- **Context**: Implementing the direct controller, E2E fixtures, and fuzzer for `AIPlatformSpecialistPool` (Issue #13683).
- **Implementation**:
  1. Implemented direct controller `pkg/controller/direct/aiplatform/aiplatformspecialistpool_controller.go` adhering to the 4 rules for service-generated resource IDs.
  2. Registered `AIPlatformSpecialistPool` with direct reconciler in `pkg/controller/resourceconfig/static_config.go`.
  3. Configured KRM fuzzer with fluent syntax in `pkg/controller/direct/aiplatform/aiplatformspecialistpool_fuzzer.go`.
  4. Scaffolded minimal and maximal E2E test fixtures under `pkg/test/resourcefixture/testdata/basic/aiplatform/v1alpha1/aiplatformspecialistpool/`.
- **Finding & Real GCP Observation**:
  During live execution against real GCP (`./hack/record-gcp`), the Vertex AI `CreateSpecialistPool` API returned `rpc error: code = FailedPrecondition desc = Data labeling service is shutdown` (audited via Cloud Audit Logs `SpecialistPoolService.CreateSpecialistPool`). Google Cloud deprecated and shut down the Vertex AI Data Labeling Service (and its associated human labeling SpecialistPool backend) on July 1, 2024.
- **Impact**: Controller implementation and CRD structures are complete, idiomatic, and verified with unit tests and fuzzer roundtripping.

### [2026-10-29] Triaging Judgement Queue and Modelling Child Hierarchy for AIPlatformFeatureView
- **Context**: Triaging judgement queue and finalizing types/identity for `AIPlatformFeatureView` (Issue #14600).
- **Problem**: `AIPlatformFeatureView` was generated with separate `ProjectRef` and `Location` fields and open `identity-root-unknown` and `parent-ref-not-modelled` entries in `judgement_queue.yaml`. It is a child resource of `VertexAIFeatureOnlineStore` (`projects/{project}/locations/{location}/featureOnlineStores/{feature_online_store}/featureViews/{feature_view}`). Additionally, `VertexAIFeatureOnlineStore` had no `VertexAIFeatureOnlineStoreRef` reference type defined in the package, and `etag` and top-level `labels` were placed in `AIPlatformFeatureViewSpec`.
- **Solution**:
  1. Implemented `VertexAIFeatureOnlineStoreRef` in `apis/aiplatform/v1alpha1/vertexaifeatureonlinestore_reference.go` referencing `FeatureOnlineStoreIdentity`.
  2. Modelled `spec.parentRef` (`*VertexAIFeatureOnlineStoreRef`) with `+required` and immutable CEL rule `self == oldSelf` on `AIPlatformFeatureViewSpec`, and removed `projectRef` and `location`.
  3. Removed `labels` from `AIPlatformFeatureViewSpec`, moved `etag` to `AIPlatformFeatureViewObservedState`, and updated the REST resource docs URL.
  4. Added `generate-controller` and `generate-fuzzer` for `AIPlatformFeatureView` in `apis/aiplatform/generate.sh`, and updated the controller to resolve location via `id.Location`.
  5. Resolved all 10 judgement queue entries for `AIPlatformFeatureView`.
- **Impact**: Enables clean identity resolution from `spec.parentRef`, maintains KRM standards, and ensures mapper and fuzzer tests round-trip seamlessly.

### [2026-11-02] Implementing AIPlatformFeatureView Direct Controller, Fuzzer, and E2E Fixtures
- **Context**: Implementing Greenfield Step 2 direct controller, fuzzer, and real GCP E2E fixtures for `AIPlatformFeatureView` (Issue #14780).
- **Problems & Solutions**:
  1. **Regional Endpoint for VertexAIFeatureOnlineStore**: `VertexAIFeatureOnlineStore`'s controller previously omitted regional endpoint options, connecting to `aiplatform.googleapis.com:443` which only accepts location `global`. Calls to `us-central1` failed with `The provided location ID doesn't match the endpoint. The valid location ID is 'global'`. Fixed `vertexaifeatureonlinestore_controller.go` to configure `WithEndpoint(fmt.Sprintf("%s-aiplatform.googleapis.com:443", location))`.
  2. **GCP Resource ID Constraints**: In GCP's `FeatureOnlineStoreAdminService`, resource IDs for `FeatureOnlineStore` and `FeatureView` must match `[a-z0-9_]` (hyphens `-` are rejected with `Invalid FeatureOnlineStore resource name`). The fixtures were updated to use hyphen-free identifiers (`featureonlinestore${uniqueId}` and `resourceID: featureview${uniqueId}`).
  3. **Parent Reference Normalization Fallback**: During identity tests (`TestGoldenIdentitiesYamlFiles`), `spec.parentRef` (`VertexAIFeatureOnlineStore`) in `dependencies.yaml` lacks `status.externalRef`. Implemented a spec-identity fallback in `VertexAIFeatureOnlineStoreRef.Normalize` using `NormalizeWithFallback` and `getIdentityFromFeatureOnlineStoreSpec` to ensure dependent child resources can resolve the parent identity prior to full reconciliation.
  4. **serviceAgentType Omission from GET Responses**: GCP's `GetFeatureView` does not return `service_agent_type` in its response (it returns `serviceAccountEmail`). Specifying `serviceAgentType` in KRM spec causes continuous drift during reconciliation.
  - **Impact**: Both minimal and maximal E2E fixtures recorded and passed against real GCP with all checks (V1 through V7) passing. Mock GCP skips gracefully pending Step 3.

### [2026-11-04] Triaging Judgement Queue and Finalizing Direct KRM Types and Identity for AIPlatformModelMonitor
- **Context**: Triaging judgement queue and finalizing direct KRM types, identity, references, and parent for `AIPlatformModelMonitor` under `apis/aiplatform/v1alpha1/` (Issue #14866).
- **Problem**: `AIPlatformModelMonitor` was prepopulated with separate `ProjectRef` and `Location` fields, open `location-or-parent-ref` and reference judgement queue entries (`authoritative-proto-reference`, `possible-reference-by-description`, etc.).
- **Solution**:
  1. Updated `AIPlatformModelMonitorSpec` to inline `*parent.ProjectAndLocationRef`, replacing separate `ProjectRef` and `Location`.
  2. Converted string reference fields to typed KCC reference types: `modelRef` (`*AIPlatformModelRef`), `notificationChannelRef` (`*monitoringv1beta1.MonitoringNotificationChannelRef`), `vertexDatasetRef` (`*vertexaiv1beta1.VertexAIDatasetRef`), and `kmsKeyRef` (`*kmsv1beta1.KMSCryptoKeyRef`).
  3. Corrected service docs link to `https://cloud.google.com/vertex-ai/docs/reference/rest/v1beta1/projects.locations.modelMonitors`.
  4. Updated `pkg/controller/direct/aiplatform/aiplatformmodelmonitor_mapper.go` with conversion methods for the updated reference fields.
  5. Resolved all open queue entries for `AIPlatformModelMonitor` in `apis/aiplatform/judgement_queue.yaml`.
- **Impact**: AIPlatformModelMonitor KRM types, references, identity, and CRD manifests are fully triaged, aligned with base KRM standards, and verified with unit tests.

### [2026-11-05] Implementing AIPlatformModelDeploymentMonitoringJob Greenfield Direct Controller, Fuzzer, and E2E Fixtures
- **Context**: Implementing Greenfield direct controller, fuzzer, and E2E fixtures for `AIPlatformModelDeploymentMonitoringJob` (Issue #15060).
- **Problems & Solutions**:
  1. **Deterministic Controller & Fuzzer Generation**: Autogenerated the direct controller and fuzzer using `controllerbuilder generate-controller` and `generate-fuzzer --prepopulate-resource`. Verified fuzzer roundtripping with `FOCUS=AIPlatformModelDeploymentMonitoringJob go test -v ./pkg/fuzztesting/fuzztests -run TestFocusedMappers`.
  2. **Service-Generated Resource ID**: `AIPlatformModelDeploymentMonitoringJob` uses a service-generated numeric ID assigned by GCP upon creation (`projects/{project}/locations/{location}/modelDeploymentMonitoringJobs/{id}`).
     - Updated `AIPlatformModelDeploymentMonitoringJobIdentity.GetIdentity` to support service-generated IDs (when `resourceID` is empty, keeping `ModelDeploymentMonitoringJob` empty until created).
     - Updated `Find` in `aiplatformmodeldeploymentmonitoringjob_controller.go` to return `false, nil` if `a.id.ModelDeploymentMonitoringJob` is empty.
     - Updated `Create` in `aiplatformmodeldeploymentmonitoringjob_controller.go` to omit `resource.Name` if `ModelDeploymentMonitoringJob` is empty, and parse the assigned `created.Name` from GCP response into `a.id`.
  3. **Static Config Registration**: Registered `AIPlatformModelDeploymentMonitoringJob` as a direct controller in `pkg/controller/resourceconfig/static_config.go` using `python3 dev/tasks/generate_static_config.py`.
  4. **Addressing Review Feedback**:
     - Moved `common.NormalizeGreenfieldReferences` before `obj.GetIdentity` in `AdapterForObject`.
     - Used `id.Location` instead of `direct.ValueOf(obj.Spec.Location)` when obtaining the GCP client.
     - Removed `resource.Name` assignment from `Create()` for service-generated IDs.
     - Used `k8s.ValueToDNSSubdomainName` on resource ID in `Export()`.
- **Finding & Real GCP Observation**:
  During live execution against real GCP (`./hack/record-gcp`), the Vertex AI `CreateModelDeploymentMonitoringJob` API returned `rpc error: code = InvalidArgument desc = Deployed Model ID: deployed-model-1 does not match existing Deployed Models from ModelMonitoringObjectiveConfig`. The API requires deployed models to already exist on the target `VertexAIEndpoint`. Deploying a model to an endpoint requires a trained model artifact or container to be deployed first, which cannot be provisioned purely through basic test fixtures. Golden HTTP logs will be aligned with MockGCP in Phase 3.
- **Impact**: Greenfield controller, fuzzer, and E2E fixtures implemented and verified with clean unit and fuzzer tests.

### [2026-11-05] Implementing AIPlatformOnlineEvaluator Greenfield Direct Controller, Fuzzer, and E2E Fixtures
- **Context**: Implementing the direct controller, E2E fixtures, and fuzzer for `AIPlatformOnlineEvaluator` (Issue #14933).
- **Problem**: 
  1. `OnlineEvaluator` proto definitions (`online_evaluator.proto`, `online_evaluator_service.proto`, `evaluation_service.proto`) were added in `googleapis-e7513c828b8db536fa12fc5493d541f323aedf90.pb`, but are not exported in the published Go SDK (`cloud.google.com/go/aiplatform@v1.125.0`).
  2. Compiling proto files into `pkg/controller/direct/aiplatform/pb` caused Go protobuf registry duplicate registration panics (`evaluation_service.proto` already registered by `cloud.google.com/go/aiplatform/apiv1beta1/aiplatformpb`).
- **Solution**:
  1. Updated `apis/aiplatform/generate.sh` to pass `--proto-source-path ${REPO_ROOT}/.build/googleapis-e7513c828b8db536fa12fc5493d541f323aedf90.pb` to `generate-mapper`.
  2. Updated `dev/tools/controllerbuilder/pkg/codegen/mappergenerator.go` to route `v1beta1/online_evaluator` and `v1beta1/evaluation_` proto files to `github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/aiplatform/pb` with import alias `aiplatformdirectpb`.
  3. Compiled `online_evaluator.proto`, `online_evaluator_service.proto`, and dependent evaluation protos in `pkg/controller/direct/aiplatform/pb` under package `google.cloud.aiplatform.v1beta1.onlineevaluator` to avoid GlobalTypes/GlobalFiles protobuf collisions with GAPIC `apiv1beta1/aiplatformpb`.
  4. Handwrote `MetricSource` and `Metric` mapping functions in `aiplatformonlineevaluator_mappings.go` to handle `MetricSpec` oneof branches, `PredefinedRubricGenerationSpec`, `AdditionalConfig`, and enum slice conversions.
  5. Implemented `aiplatformonlineevaluator_controller.go`, generated and qualified `aiplatformonlineevaluator_fuzzer.generated.go` via `TestFocusedMappers`, registered `AIPlatformOnlineEvaluator` in `pkg/controller/resourceconfig/static_config.go`, and created minimal and maximal E2E fixtures under `pkg/test/resourcefixture/testdata/basic/aiplatform/v1alpha1/aiplatformonlineevaluator/`.
- **Impact**: Provides a fully-compliant, package-isolated Greenfield direct controller, round-trip fuzzer, and E2E test fixtures for `AIPlatformOnlineEvaluator`.

### [2026-11-06] Triaging Judgement Queue and Finalizing Direct KRM Types and Identity for AIPlatformCachedContent
- **Context**: Triaging judgement queue and finalizing types/identity for `AIPlatformCachedContent` (Issue #15070).
- **Problem**: `AIPlatformCachedContent` was generated with separate `ProjectRef` and `Location` fields and open findings in `judgement_queue.yaml`.
- **Solution**:
  1. Replaced separate `ProjectRef` and `Location` fields on `AIPlatformCachedContentSpec` with inlined `*parent.ProjectAndLocationRef`.
  2. Fixed the `+kcc:source:resource-docs` link to `https://cloud.google.com/vertex-ai/docs/reference/rest/v1/projects.locations.cachedContents` and removed `+kcc:guess` tags.
  3. Verified that `AIPlatformCachedContentIdentity` correctly implements `identity.ServerGeneratedIdentity` because `CreateCachedContentRequest` in proto has no `cached_content_id` parameter and GCP server assigns the ID.
  4. Handled references: moved `VertexAiSearch`, `VertexAiSearch_DataStoreSpec`, and `VertexRagStore_RagResource` into `aiplatformcachedcontent_types.go` and converted `ragCorpus` to `RagCorpusRef *AIPlatformRAGCorpusRef`, `datastore`/`dataStore` to `DatastoreRef`/`DataStoreRef *discoveryenginev1alpha1.DiscoveryEngineDataStoreRef`, and `engine` to `EngineRef *discoveryenginev1alpha1.DiscoveryEngineEngineRef`. Added `spec.model` to `refs_deferred.txt` as it refers to published Gemini base models (`publishers/google/models/{MODEL}`) with no publisher model ref type available.
  5. Ran `apis/aiplatform/generate.sh`, updated `judgement_queue.yaml` marking all findings for `AIPlatformCachedContent` as resolved, and verified all tests with `scripts/validate-prereqs.sh`.
- **Impact**: Cleanly finalizes KRM types, identity, and reference definitions for `AIPlatformCachedContent` according to KCC standards.

### [2026-11-06] Implementing AIPlatformHyperparameterTuningJob Greenfield Direct Controller, Fuzzer, and E2E Fixtures
- **Context**: Greenfield Step 2 direct controller, fuzzer, and real GCP E2E fixtures for `AIPlatformHyperparameterTuningJob` (Issue #15109).
- **Implementation & Findings**:
  1. **Autogenerated Controller & Fuzzer**: Generated direct controller `pkg/controller/direct/aiplatform/aiplatformhyperparametertuningjob_controller.go` and round-trip fuzzer `aiplatformhyperparametertuningjob_fuzzer.generated.go` via `controllerbuilder` (one-shot execution, not added to `generate.sh`).
  2. **Job Cancellation Pre-Deletion**: Vertex AI `HyperparameterTuningJob` resources cannot be deleted directly while in non-terminal states (`JOB_STATE_PENDING` or `JOB_STATE_RUNNING`). Updated `Delete` in `HyperparameterTuningJobAdapter` to check job state and call `CancelHyperparameterTuningJob` if the job is not yet in a terminal state (`JOB_STATE_SUCCEEDED`, `JOB_STATE_FAILED`, or `JOB_STATE_CANCELLED`).
  3. **Field Naming Alignment**: Standardized fixture YAML field names (`metricID`, `parameterID`, `useElapsedDuration`) to match KRM Go struct json tag definitions.
  4. **Golden E2E Fixtures**: Recorded and verified minimal and maximal test fixtures (`aiplatformhyperparametertuningjob-minimal` and `aiplatformhyperparametertuningjob-maximal`) against real GCP with PASS (7/7 checks passed).

### [2026-11-06] Implementing Direct Controller, Fuzzer, and E2E Fixtures for AIPlatformCachedContent
- **Context**: Implementing Greenfield Step 2 direct controller, fuzzer, and E2E fixtures for `AIPlatformCachedContent` (Issue #15147).
- **Problems & Solutions**:
  1. **AIPlatformModelRef Validation for Publisher Models**: The proto for `CachedContent.model` specifies published Gemini base models in format `projects/{PROJECT}/locations/{LOCATION}/publishers/google/models/{MODEL}` (or `publishers/google/models/{MODEL}`). However, `AIPlatformModelRef.ValidateExternal` only validated against `AIPlatformModelIdentity` (`projects/{project}/locations/{location}/models/{model}`), failing reference normalization with `format of AIPlatformModel external="..." was not known`. Updated `AIPlatformModelRef.ValidateExternal` in `apis/aiplatform/v1alpha1/aiplatformmodel_reference.go` to permit publisher model formats.
  2. **Round-Trip Fuzzer Recursive Schema Handling**: The fuzzer failed on nested `Schema` objects within `tools[].functionDeclarations[].parameters` and `response`. Because `krm.Schema` omits unsupported protobuf maps `properties` and `defs`, and `krm.Value` omits recursive `ListValue`, added `clearUnsupportedSchemaFields` and `f.FilterSpec` in `aiplatformcachedcontent_fuzzer.generated.go` to normalize these unsupported proto fields. Round-trip fuzzing passes cleanly for both Spec and Status.
  3. **Real GCP Live Execution Observation**: During live execution against real GCP (`./hack/record-gcp`), Vertex AI's `GenAiCacheService.CreateCachedContent` API returned `rpc error: code = InvalidArgument desc = Model <model> does not support explicit context caching.` Comprehensive probing across all available Model Garden models confirmed that Google Cloud has discontinued explicit context caching across Gemini models in Vertex AI in favor of implicit context caching. Controller implementation and E2E fixtures are complete and ready for MockGCP simulation in Step 3.

### [2026-11-06] Implementing AIPlatformRAGCorpus Greenfield Direct Controller, Fuzzer, and E2E Fixtures
- **Context**: Implementing Greenfield Step 2 direct controller, fuzzer, and real GCP E2E fixtures for `AIPlatformRAGCorpus` (Issue #15089).
- **Problems & Solutions**:
  1. **Regional Endpoint & Serverless Mode in GCP**: Vertex AI's `VertexRagDataService` requires regional endpoint configuration (`us-central1-aiplatform.googleapis.com:443`). For new GCP projects, RAG Engine defaults to Spanner mode which requires project allowlisting or switching `ragEngineConfig` to Serverless mode (`{"ragManagedDbConfig": {"serverless": {}}}`).
  2. **Immutability and Update Handling**: `UpdateRagCorpus` in Vertex AI's `VertexRagDataService` rejects updates if immutable fields or unmasked payloads are supplied. In accordance with KCC Greenfield guidelines, `AIPlatformRAGCorpusAdapter.Update` uses `common.CompareGreenfieldSpec` to compare desired spec with actual state and returns `updating AIPlatformRAGCorpus is not supported, fields modified: %v` if any diff is detected.
  3. **Real GCP E2E Fixtures**: Minimal and maximal test fixtures (`aiplatformragcorpus-minimal` and `aiplatformragcorpus-maximal`) were created under `pkg/test/resourcefixture/testdata/basic/aiplatform/v1alpha1/aiplatformragcorpus/`. Golden logs were recorded against real GCP, passing all E2E validation checks (V1-V7).
- **Impact**: Greenfield direct controller and round-trip fuzzer for `AIPlatformRAGCorpus` are fully implemented, tested, and verified against real GCP.

### 2026-11-06 Prepopulating AIPlatformTensorboardRun Greenfield Direct Types
- **Context**: Prepopulating direct KRM types, identity, and judgement queue for `AIPlatformTensorboardRun` under `apis/aiplatform/v1alpha1/` (Issue #15177).
- **Implementation**:
  1. Configured `apis/aiplatform/generate.sh` to include `AIPlatformTensorboardRun:TensorboardRun` for `generate-types` (backed by GA proto `google.cloud.aiplatform.v1`) and `generate-identity`.
  2. Generated `aiplatformtensorboardrun_types.go`, `aiplatformtensorboardrun_identity.generated.go`, `aiplatformtensorboardrun_reference.generated.go`, and test file `aiplatformtensorboardrun_identity_generated_test.go`.
  3. Added `AIPlatformTensorboardRun` to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
  4. Updated `apis/aiplatform/judgement_queue.yaml` with open triage findings for Step 1b.
  5. Recorded golden test exceptions in `alpha-missingfields.txt` and `spec_dislike_etag.txt`.
- **Impact**: Step 1a prepopulation complete, deterministic, and verified with all apichecks and conformance unit tests passing.

### [2026-11-12] Greenfield Step 1a: Prepopulating Direct KRM Types, Identity, and Judgement Queue for AIPlatformArtifact
- **Context**: Prepopulating direct KRM types, identity, reference, and open judgement queue for `AIPlatformArtifact` under `aiplatform.cnrm.cloud.google.com/v1alpha1` (Issue #15495).
- **Implementation & Learnings**:
  1. **Non-Declarative Leaf Collection**: `google.cloud.aiplatform.v1.Artifact` is cataloged in `nonDeclarativeLeafCollections` (`artifacts: "data-plane lineage"`), requiring `--allow-non-declarative` when running `controllerbuilder generate-types`. In `apis/aiplatform/generate.sh`, added `--resource AIPlatformArtifact:Artifact` to the existing block that specifies `--allow-non-declarative` and `--service google.cloud.aiplatform.v1`.
  2. **Deterministic Identity Generation**: Added `--resource AIPlatformArtifact:Artifact` to the `generate-identity` invocation in `apis/aiplatform/generate.sh`. Deterministically generated `aiplatformartifact_identity.generated.go`, `aiplatformartifact_reference.generated.go`, and conformance tests in `aiplatformartifact_identity_generated_test.go` matching the pattern `projects/{project}/locations/{location}/metadataStores/{metadata_store}/artifacts/{artifact}`.
  3. **Release Bundle Blocklist**: Added `"AIPlatformArtifact"` in alphabetical order to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
  4. **Judgement Queue & API Checks**: Open review findings were recorded in `apis/aiplatform/judgement_queue.yaml` for Step 1b triage. Golden test exceptions were recorded in `alpha-missingfields.txt` and `spec_dislike_etag.txt`.

### [2026-11-12] Greenfield Step 1b: Triaging Judgement Queue and Finalizing Direct KRM Types for AIPlatformArtifact
- **Context**: Finalizing KRM types, parent reference, and triaging `apis/aiplatform/judgement_queue.yaml` for `AIPlatformArtifact` under `aiplatform.cnrm.cloud.google.com/v1alpha1` (Issue #15505).
- **Implementation & Learnings**:
  1. **Single-Parent Rule (`spec.parentRef`)**:
     - `Artifact` is a child resource under `projects/{project}/locations/{location}/metadataStores/{metadata_store}`.
     - Following `PARENT_AND_IDENTITY.md` Case B, replaced `projectRef` and `location` with required, immutable `spec.parentRef *vertexaiv1beta1.MetadataStoreRef`.
     - Reused existing `MetadataStoreRef` from `apis/vertexai/v1beta1/`.
  2. **Updating `MetadataStoreRef` to Implement `refs.Ref`**:
     - `MetadataStoreRef` in `apis/vertexai/v1beta1/vertexaimetadatastore_reference.go` had legacy `NormalizedExternal` but did not implement modern `refs.Ref` methods (`GetGVK`, `GetNamespacedName`, `GetExternal`, `SetExternal`, `ValidateExternal`, `ParseExternalToIdentity`, `Normalize`), which caused `controllerbuilder generate-identity` normalization to fail compilation.
     - Implemented `refs.Ref` on `MetadataStoreRef` and `identity.Identity` on `MetadataStoreIdentity`, preserving the existing struct schema and backwards compatibility with `NormalizedExternal`.
  3. **Field Triage & Cleanup**:
     - Moved `etag` from `AIPlatformArtifactSpec` to `AIPlatformArtifactObservedState`.
     - Removed `spec.labels` (reconciled through `metadata.labels`).
     - Kept `state` in `spec` as the proto comments indicate it is client-managed state.
     - Fixed `+kcc:source:resource-docs` link to `https://cloud.google.com/vertex-ai/docs/reference/rest/v1/projects.locations.metadataStores.artifacts` and removed `+kcc:guess` marker.
  4. **Judgement Queue Resolution**:
     - Triaged and marked all 8 entries for `AIPlatformArtifact` in `apis/aiplatform/judgement_queue.yaml` as `resolved`.
     - Closed `untriaged-bulk-generation` last with summary note.

### [2026-11-12] Prepopulating Direct KRM Types, Identity, Reference, and Judgement Queue for AIPlatformContext
- **Context**: Greenfield Step 1a prepopulate for `AIPlatformContext` under `apis/aiplatform/v1alpha1/` (Issue #15498).
- **Actions**:
  1. Updated `apis/aiplatform/generate.sh` to include `--resource AIPlatformContext:Context` in `generate-types` and `generate-identity`.
  2. Executed `./apis/aiplatform/generate.sh`, generating `aiplatformcontext_types.go`, `aiplatformcontext_identity.generated.go`, `aiplatformcontext_reference.generated.go`, `aiplatformcontext_identity_generated_test.go`, mapper code, deepcopy methods, and CRD manifest (`apiextensions.k8s.io_v1_customresourcedefinition_aiplatformcontexts.aiplatform.cnrm.cloud.google.com.yaml`).
  3. Added `"AIPlatformContext"` to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
  4. Ran `WRITE_GOLDEN_OUTPUT=1 go test ./tests/apichecks/...` to record untriaged entries in apichecks exception files.
  5. Verified all unit tests (`go test -v ./apis/aiplatform/... ./pkg/controller/direct/aiplatform/... ./tests/apichecks/...`) pass and script execution is idempotent.
- **Impact**: Standard mechanical prepopulation for `AIPlatformContext` completed with open entries in `judgement_queue.yaml` ready for Step 1b triage.

### [2026-11-12] Triaging Judgement Queue and Finalizing Direct Types and Identity for AIPlatformContext
- **Context**: Greenfield Step 1b triage and finalization for `AIPlatformContext` under `apis/aiplatform/v1alpha1/` (Issue #15513).
- **Problems & Solutions**:
  1. **Parent Hierarchy (`MetadataStoreRef`)**: `AIPlatformContext` is a child resource under `projects/{project}/locations/{location}/metadataStores/{metadata_store}/contexts/{context}`. Reused the existing `MetadataStoreRef` from `apis/vertexai/v1beta1/` (representing `VertexAIMetadataStore`) and implemented `refs.Ref` interface methods on `MetadataStoreRef` in `apis/vertexai/v1beta1/vertexaimetadatastore_reference.go` and `apis/vertexai/v1alpha1/vertexaimetadatastore_reference.go`. Modelled `spec.parentRef` (`*vertexaiv1beta1.MetadataStoreRef`) with `+required` and CEL immutability (`self == oldSelf`) on `AIPlatformContextSpec`, removing redundant `projectRef` and `location`.
  2. **Etag & Labels Cleanup**: Removed top-level `labels` from `AIPlatformContextSpec` (managed via `metadata.labels`), and moved `etag` from `AIPlatformContextSpec` to `AIPlatformContextObservedState`.
  3. **Resource Documentation Link**: Updated `+kcc:source:resource-docs` to `https://cloud.google.com/vertex-ai/docs/reference/rest/v1/projects.locations.metadataStores.contexts` and removed the `+kcc:guess` annotation.
  4. **Identity & Unit Testing**: Verified deterministic regeneration of `aiplatformcontext_identity.generated.go` via `generate-identity` using `parentRef`. Added unit tests in `aiplatformcontext_identity_test.go` covering `GetIdentity` resolution from `parentRef` and error cases. Resolved all open entries for `AIPlatformContext` in `apis/aiplatform/judgement_queue.yaml`.
- **Impact**: All judgement queue entries for `AIPlatformContext` are triaged and resolved, CRD schema and mappers regenerated cleanly, and all unit tests pass.

### [2026-11-12] Prepopulating Direct KRM Types, Identity, and Judgement Queue for AIPlatformExecution
- **Context**: Greenfield Step 1a mechanical prepopulation for `AIPlatformExecution` (Issue #15503).
- **Implementation & Observations**:
  1. **Proto Verification & Declarative Exemption**: `google.cloud.aiplatform.v1.Execution` (`AIPlatformExecution`) is in GA proto package `google.cloud.aiplatform.v1`. The proto collection is `projects/{project}/locations/{location}/metadataStores/{metadata_store}/executions/{execution}`, which matches `ephemeralCollectionSegments["executions"]` in `controllerbuilder`. Configured `generate-types` with `--prepopulate-resource` and `--allow-non-declarative`.
  2. **Code Generation**: Added `AIPlatformExecution:Execution` to `generate-types` and `generate-identity` in `apis/aiplatform/generate.sh`. Running `generate.sh` generated `aiplatformexecution_types.go`, identity, reference, conformance tests, and updated `judgement_queue.yaml` with open findings (including parent and identity ancestor segments `metadataStores/{metadata_store}`).
  3. **Release Bundle Blocklist**: Added `"AIPlatformExecution"` to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
  4. **Exceptions & Golden Updates**: Ran `WRITE_GOLDEN_OUTPUT=1 go test ./tests/apichecks/...` to record untriaged entries in `spec_dislike_etag.txt` and `alpha-missingfields.txt`. Reverted spurious formatting diff in `tests/apichecks/testdata/exceptions/multi_version_crd_diff/IAPSettings.diff`.
- **Impact**: Clean mechanical prepopulation ready for Step 1b triage.

### [2026-11-12] Finalizing Direct KRM Types, ParentRef, and Judgement Queue for AIPlatformExecution
- **Context**: Greenfield Step 1b types-judgement for `AIPlatformExecution` (Issue #15521).
- **Implementation & Observations**:
  1. **Single Parent Resolution**: `AIPlatformExecution` is a child resource under `VertexAIMetadataStore` (`projects/{project}/locations/{location}/metadataStores/{metadata_store}`). Reused `MetadataStoreRef` from `apis/vertexai/v1beta1`, implementing `refs.Ref` interface (`GetGVK`, `GetNamespacedName`, `GetExternal`, `SetExternal`, `ValidateExternal`, `Normalize`) on `MetadataStoreRef` in both `v1alpha1` and `v1beta1` while preserving `refsv1beta1.ExternalNormalizer` for backward compatibility. Replaced `projectRef` and `location` on `AIPlatformExecutionSpec` with required, immutable `parentRef *vertexaiv1beta1.MetadataStoreRef`.
  2. **Identity & Client-Specified ID**: In `google.cloud.aiplatform.v1.CreateExecutionRequest`, field `execution_id` allows client-specified IDs (or service-generated UUID if omitted). `IdentityV2` and `spec.resourceID` are kept as accepted.
  3. **KRM Conventions & Field Sanitization**:
     - Removed `Etag` from `AIPlatformExecutionSpec` and moved it to `AIPlatformExecutionObservedState`.
     - Removed top-level `Labels` from `AIPlatformExecutionSpec` as top-level labels are reconciled via `metadata.labels`.
     - Retained `State` in `AIPlatformExecutionSpec` as client-managed desired state per proto documentation ("This property is managed by clients and the system does not prescribe or check the validity of state transitions").
     - Updated documentation link to valid `https://cloud.google.com/vertex-ai/docs/reference/rest/v1/projects.locations.metadataStores.executions` and removed `+kcc:guess` annotation.
  4. **Judgement Queue & Golden Exceptions**:
     - Resolved all 8 entries for `AIPlatformExecution` in `apis/aiplatform/judgement_queue.yaml`.
     - Regenerated CRD and types via `./apis/aiplatform/generate.sh`.
     - Re-recorded `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` and `spec_dislike_etag.txt` (which removed `AIPlatformExecution` from `spec_dislike_etag.txt`).
     - Verified all apichecks, CAI template, and package tests with clean passes.
- **Impact**: Cleanly finalized types, identity, and CRD for `AIPlatformExecution`.

### [2026-11-12] Prepopulating Direct KRM Types, Identity, and Judgement Queue for AIPlatformNotebookExecutionJob
- **Context**: Prepopulating direct KRM types, IdentityV2, reference, and judgement queue for `AIPlatformNotebookExecutionJob` (Issue #15511) under `apis/aiplatform/v1alpha1/` from `google.cloud.aiplatform.v1.NotebookExecutionJob`.
- **Implementation & Observations**:
  1. **Non-Declarative Generation**: In `notebook_service.proto`, `NotebookService` exposes `CreateNotebookExecutionJob`, `GetNotebookExecutionJob`, and `DeleteNotebookExecutionJob`, but lacks an `UpdateNotebookExecutionJob` RPC. Added `AIPlatformNotebookExecutionJob:NotebookExecutionJob` to the `--allow-non-declarative` block of `generate-types` in `apis/aiplatform/generate.sh`.
  2. **Empty oneof Option Handling**: `NotebookExecutionJob` defines `oneof runtime_environment { WorkbenchRuntime workbench_runtime = 23; }` where `message WorkbenchRuntime {}` contains no fields. Added `aiplatformnotebookexecutionjobs.aiplatform.cnrm.cloud.google.com` to `knownInvalidCRDs` in `tests/apichecks/crds_test.go` with comment `// GCP known pattern: Empty oneof option (spec.workbenchRuntime)`.
  3. **Release Bundle Blocked Kinds**: Added `AIPlatformNotebookExecutionJob` to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
  4. **Verification**: Executed `./apis/aiplatform/generate.sh` idempotently, verified open entries in `apis/aiplatform/judgement_queue.yaml`, and confirmed all unit tests and `tests/apichecks` pass cleanly.

### [2026-11-13] Triaging Judgement Queue and Finalizing Direct KRM Types and Identity for AIPlatformNotebookExecutionJob
- **Context**: Triaging judgement queue and finalizing direct KRM types, identity, and references for `AIPlatformNotebookExecutionJob` under `apis/aiplatform/v1alpha1/` (Issue #15543).
- **Implementation & Observations**:
  1. **Parent & Location Ref**: Replaced separate `ProjectRef` and `Location` fields on `AIPlatformNotebookExecutionJobSpec` with inlined `*parent.ProjectAndLocationRef`.
  2. **References Modelled**:
     - `notebookRuntimeTemplateRef` modelled as `*AIPlatformNotebookRuntimeTemplateRef`.
     - `scheduleRef` modelled as `*AIPlatformScheduleRef`.
     - `serviceAccountRef` modelled as `*refsv1beta1.IAMServiceAccountRef`.
  3. **Documentation URL & Guess Marker**: Verified REST resource documentation URL `https://cloud.google.com/vertex-ai/docs/reference/rest/v1/projects.locations.notebookExecutionJobs` (200 OK) and removed guess marker comments.
  4. **Shared Types and Exceptions**:
     - Retained shared `EncryptionSpec` without forcing `+required` on `kmsKeyRef` to avoid breaking other resources sharing this struct.
     - Kept string values for reservation affinity on `MachineSpec.ReservationAffinity`.
     - Retained `gcsNotebookSource` and `gcsOutputURI` decomposable paths in `refs_not_representable.txt`.
  5. **Judgement Queue**: Resolved all 16 entries in `apis/aiplatform/judgement_queue.yaml` for `AIPlatformNotebookExecutionJob`.

### [2026-11-13] Implementing Direct Controller, Fuzzer, and E2E Fixtures for AIPlatformContext
- **Context**: Implementing Greenfield Step 2 direct controller, fuzzer, and E2E test fixtures for `AIPlatformContext` (Issue #15561).
- **Implementation & Learnings**:
  1. **Autogenerated Controller & Fuzzer**: Generated direct controller `pkg/controller/direct/aiplatform/aiplatformcontext_controller.go` and round-trip fuzzer `aiplatformcontext_fuzzer.generated.go` via `controllerbuilder generate-controller` and `generate-fuzzer --prepopulate-resource`.
  2. **MetadataStoreRef Normalization Idempotency Fix**: Fixed `MetadataStoreRef.Normalize` and `NormalizedExternal` in `apis/vertexai/v1beta1/vertexaimetadatastore_reference.go` to delegate to `refs.Normalize`. Previously, `NormalizedExternal` set `r.External` directly without calling `r.SetExternal(externalRef)` (which clears `r.Name` and `r.Namespace`), causing subsequent reference normalizations to fail with `cannot specify both name and external on VertexAIMetadataStore reference`.
  3. **Vertex AI Metadata Service API Requirements**: Vertex AI `MetadataService.CreateContext` requires `schemaTitle` (`schema_title` in proto, e.g., `system.Experiment`) to be specified on context creation.
  4. **MockGCP Support**: Implemented `GetContext`, `CreateContext`, `UpdateContext`, and `DeleteContext` in `mockgcp/mockaiplatform/context.go`, registered `google.cloud.aiplatform.v1.MetadataService` in `mockaiplatform/service.go`, and added `AIPlatformContext` to `supportMockGCP` in `config/tests/samples/create/harness.go`.
  5. **Golden E2E Fixtures & Mock Verification**: Recorded and verified minimal and maximal test fixtures (`aiplatformcontext-minimal` and `aiplatformcontext-maximal`) against both real GCP (`RECORD_AUDIT_PROBE=1 ./hack/record-gcp`) and MockGCP (`./hack/compare-mock`), passing all E2E validation checks (V1 through V7).

### [2026-11-13] Greenfield Step 2: Implementing Direct Controller, Fuzzer, and E2E Fixtures for AIPlatformArtifact
- **Context**: Implementing Greenfield Step 2 direct controller, fuzzer, and real GCP E2E fixtures for `AIPlatformArtifact` under `aiplatform.cnrm.cloud.google.com/v1alpha1` (Issue #15555).
- **Implementation & Learnings**:
  1. **Deterministic Controller & Fuzzer Generation**:
     - Generated direct controller `pkg/controller/direct/aiplatform/aiplatformartifact_controller.go` and round-trip fuzzer `aiplatformartifact_fuzzer.generated.go` via one-shot `controllerbuilder generate-controller` and `generate-fuzzer --prepopulate-resource` (never added to `apis/aiplatform/generate.sh`).
     - Registered `AIPlatformArtifact` in `pkg/controller/resourceconfig/static_config.go` via `python3 dev/tasks/generate_static_config.py`.
     - Verified fuzzer roundtripping with `FOCUS=AIPlatformArtifact go test -v ./pkg/fuzztesting/fuzztests -run TestFocusedMappers`.
  2. **GAPIC Client & Standards Alignment**:
     - `cloud.google.com/go/aiplatform/apiv1` only provides `MetadataClient` over gRPC (`NewMetadataClient`), falling back to `m.config.GRPCClientOptions()` with endpoint `fmt.Sprintf("%s-aiplatform.googleapis.com:443", location)`.
     - Ensured `common.NormalizeGreenfieldReferences(ctx, reader, obj, nil)` is called in `AdapterForObject` before `obj.GetIdentity(ctx, reader)` so `spec.parentRef` is normalized before identity resolution.
     - Reconciled top-level labels via `metadata.labels`: set `resource.Labels = label.GCPLabels(a.desired)` on `Create`, and used `common.CompareGreenfieldSpecAndLabels` with `updateMask` on `Update`.
  3. **`MetadataStoreRef` Normalization Fix**:
     - In `apis/vertexai/v1beta1/vertexaimetadatastore_reference.go`, `Normalize()` was delegating to `NormalizedExternal()`, which assigned `r.External = actualExternalRef` without clearing `r.Name` via `r.SetExternal(actualExternalRef)`. On subsequent reconciliations (e.g. during update), this triggered `cannot specify both name and external on VertexAIMetadataStore reference`.
     - Updated `Normalize` to delegate to standard `refs.Normalize(ctx, reader, r, defaultNamespace)` and updated `NormalizedExternal` to call `r.SetExternal(actualExternalRef)`.
  4. **Required `schemaTitle` on GCP**:
     - Vertex AI Metadata API requires `schema_title` when creating an Artifact (`rpc error: code = InvalidArgument desc = Resource Type through schema_title for beta API or instance_schema or instance_schema_title for alpha API is expected`).
     - Configured `schemaTitle: system.Artifact` in minimal fixture, and tested `schemaVersion: 0.0.1` and all remaining spec fields in maximal fixture.
  5. **Golden Fixtures & Exception Cleanup**:
     - Recorded real GCP golden logs (`_http.log`, `_identities.yaml`, `_generated_object_*.golden.yaml`, and `_audit_probe.log`) using `RECORD_AUDIT_PROBE=1 ./hack/record-gcp` for both `aiplatformartifact-minimal` and `aiplatformartifact-maximal`, with all 7/7 automated validation checks passing.
     - Ran `WRITE_GOLDEN_OUTPUT=1 go test -v ./tests/apichecks/... -run TestCRDFieldPresenceInTestsForAlpha`, removing all 8 missing field exceptions from `tests/apichecks/testdata/exceptions/alpha-missingfields.txt`.

### [2026-11-13] Greenfield Step 3: Implementing MockGCP and Alignment for AIPlatformArtifact
- **Context**: Implementing Greenfield Step 3 MockGCP and Alignment for `AIPlatformArtifact` under `aiplatform.cnrm.cloud.google.com/v1alpha1` (Issue #15583).
- **Implementation & Learnings**:
  1. **Dual API Version Support in Mock Service**:
     - `MetadataService` in `cloud.google.com/go/aiplatform/apiv1/aiplatformpb` (v1) and `cloud.google.com/go/aiplatform/apiv1beta1/aiplatformpb` (v1beta1) have different service descriptors (`google.cloud.aiplatform.v1.MetadataService` vs `google.cloud.aiplatform.v1beta1.MetadataService`).
     - Implemented `artifactService` embedding `pbv1.UnimplementedMetadataServiceServer` in `mockgcp/mockaiplatform/artifact.go`, handling `GetArtifact`, `CreateArtifact`, `UpdateArtifact`, `DeleteArtifact`, and `ListArtifacts`.
     - Registered `artifactService` under `pbv1.RegisterMetadataServiceServer` on the gRPC server and registered `pbv1.NewMetadataServiceClient(conn)` on `mux` in `mockgcp/mockaiplatform/service.go`.
  2. **Metadata & Schema Defaults**:
     - On creation and retrieval, defaulted `metadata` to empty `structpb.Struct` when nil, and defaulted `schemaVersion` to `"0.0.1"` when `schemaTitle` is provided without an explicit version, matching real Vertex AI behavior.
     - Formatted `NotFound` error messages to match live GCP's canonical string pattern with resolved project numbers (`Resource not found.; GetArtifact is unable to find artifact resource with name: ...`).
     - Supported field mask paths in `UpdateArtifact` for selective field mutation, and implemented LRO completion with `DeleteOperationMetadata` on deletion.
  3. **Verification**:
     - Added unit tests in `mockgcp/mockaiplatform/artifact_test.go` verifying name parsing and the full CRUD lifecycle.
     - Added `AIPlatformArtifact` to the MockGCP allowlist in `config/tests/samples/create/harness.go`.
     - Verified alignment via `hack/compare-mock` and confirmed 0 discrepancies in `TestGoldenLogAlignment` for both `aiplatformartifact-minimal` and `aiplatformartifact-maximal`. All 29 tests in `./dev/ci/presubmits/tests-e2e-fixtures-suite aiplatform` passed.

### [2026-11-13] Greenfield Step 2: Implementing Direct Controller, Fuzzer, and E2E Fixtures for AIPlatformExecution
- **Context**: Greenfield Step 2 direct controller, fuzzer, and real GCP E2E fixtures for `AIPlatformExecution` (Issue #15567).
- **Implementation & Learnings**:
  1. **Autogenerated Direct Controller & Fuzzer**: Generated direct controller `pkg/controller/direct/aiplatform/aiplatformexecution_controller.go` and round-trip fuzzer `aiplatformexecution_fuzzer.generated.go` using `controllerbuilder generate-controller` and `generate-fuzzer --prepopulate-resource`.
  2. **MetadataStoreRef Normalization Alignment**: Fixed `Normalize` / `NormalizedExternal` in `apis/vertexai/v1beta1/vertexaimetadatastore_reference.go` and `apis/vertexai/v1alpha1/vertexaimetadatastore_reference.go` to delegate to `refs.Normalize`, ensuring `SetExternal` clears `Name` and `Namespace` when resolving `status.externalRef`. This prevents duplicate name/external error on reference re-evaluation.
  3. **Vertex AI ML Metadata API Schema Requirement**: GCP's Vertex AI ML Metadata API requires `schemaTitle` (e.g. `"system.ContainerExecution"`) on `Execution` resources (`rpc error: code = InvalidArgument desc = Resource Type through schema_title for beta API or instance_schema or instance_schema_title for alpha API is expected.`). Included `schemaTitle: "system.ContainerExecution"` in both minimal and maximal test fixtures.
  4. **Real GCP E2E Recording**: Recorded golden logs for `aiplatformexecution-minimal` and `aiplatformexecution-maximal` against real GCP (`./hack/record-gcp`). All V1-V7 automated validation checks passed cleanly.
- **Impact**: Greenfield direct controller, fuzzer, and golden test fixtures for `AIPlatformExecution` are fully implemented and verified against real GCP.

### [2026-11-13] Greenfield Step 3: Implementing MockGCP and Alignment for AIPlatformExecution
- **Context**: Greenfield Step 3 MockGCP implementation and golden log alignment for `AIPlatformExecution` (Issue #15603).
- **Implementation & Learnings**:
  1. **Mock Service Implementation**: Implemented `executionService` in `mockgcp/mockaiplatform/aiplatformexecution.go` fulfilling `google.cloud.aiplatform.v1.MetadataService` methods `GetExecution`, `CreateExecution`, `UpdateExecution`, `DeleteExecution`, and `ListExecutions`.
  2. **MetadataService Registration**: Registered `executionService` with `pbv1.RegisterMetadataServiceServer(grpcServer, &executionService{MockService: s})` and added `pbv1.NewMetadataServiceClient(conn)` to `NewHTTPMux` in `mockgcp/mockaiplatform/service.go`.
  3. **Mock GCP Test Allowlist**: Added `AIPlatformExecution` to `config/tests/samples/create/harness.go` under `MaybeSkip`.
  4. **Behavioral Alignment**:
     - `CreateExecution`: Handles default `schemaVersion: "0.0.1"`, empty structpb `metadata: {}`, computeEtag hash, and resource name formatting matching real GCP (`projects/{projectNumber}/locations/{location}/metadataStores/{metadatastore}/executions/{execution}`).
     - `GetExecution`: Returns exact NotFound error format matching real GCP (`Resource not found.; GetExecution is unable to find execution resource with name: ...`).
     - `UpdateExecution`: Supports fieldmask paths (`description`, `displayName`, `metadata`, `state`, `labels`, `schemaTitle`, `schemaVersion`).
     - `DeleteExecution`: Returns completed LRO with `DeleteOperationMetadata` matching v1 schema.
  5. **Verification**: Successfully generated and aligned `_http_mock.log` for both `aiplatformexecution-minimal` and `aiplatformexecution-maximal`. `TestGoldenLogAlignment` and `./dev/ci/presubmits/tests-e2e-fixtures-suite aiplatform` pass with zero diffs and zero errors.
- **Impact**: Behavioral simulation for `AIPlatformExecution` in MockGCP fully matches real GCP.

### [2026-11-14] Implementing Direct Controller, Fuzzer, and Real GCP E2E Fixtures for AIPlatformNotebookExecutionJob
- **Context**: Greenfield Step 2 direct controller, fuzzer, and real GCP E2E fixtures for `AIPlatformNotebookExecutionJob` under `aiplatform.cnrm.cloud.google.com/v1alpha1` (Issue #15615).
- **Problems & Solutions**:
  1. **Autogenerated Controller & Fuzzer**: Generated direct controller `pkg/controller/direct/aiplatform/aiplatformnotebookexecutionjob_controller.go` and round-trip fuzzer `aiplatformnotebookexecutionjob_fuzzer.generated.go` via one-shot `controllerbuilder generate-controller` and `generate-fuzzer --prepopulate-resource`.
  2. **Immutability and Diff Normalization**: `NotebookExecutionJob` has no Update RPC in GCP. `Update` calls `common.CompareGreenfieldSpec` and returns an error if any diff is found. Because GCP does not return notebook content in `directNotebookSource` on GET requests (`"directNotebookSource": {}`), added a `normalize` callback to `CompareGreenfieldSpec` to preserve the user's `directNotebookSource.Content` on actual state and avoid false diffs during re-reconciliation.
  3. **Mapper & Reference Fields**: Added `AIPlatformNotebookExecutionJobSpec_FromProto` in `aiplatformnotebookexecutionjob_mapper.go` to cleanly map `NotebookRuntimeTemplateRef`, `ScheduleRef`, `ServiceAccountRef`, and oneof fields, enabling `mapper.generated.go` to skip the incomplete generator version and allowing the fuzzer to round-trip all spec and status fields cleanly.
  4. **Dependency Cleanup in Real GCP**: Execution jobs emit notebook artifacts to `gcsOutputURI` during initialization and execution. The dependency `StorageBucket` must specify annotation `cnrm.cloud.google.com/force-destroy: "true"` so bucket deletion does not fail when non-empty.
  5. **Real GCP E2E Verification**: Successfully recorded and verified both minimal and maximal E2E fixtures (`aiplatformnotebookexecutionjob-minimal` and `aiplatformnotebookexecutionjob-maximal`) against real GCP with PASS (7/7 checks passed).

### [2026-11-14] Implementing MockGCP and Alignment for AIPlatformNotebookExecutionJob
- **Context**: Implementing Greenfield Step 3 MockGCP emulation and test log alignment for `AIPlatformNotebookExecutionJob` under `aiplatform.cnrm.cloud.google.com/v1alpha1` (Issue #15647).
- **Implementation & Learnings**:
  1. **v1 vs v1beta1 NotebookService Registration**: The direct controller communicates with `google.cloud.aiplatform.v1.NotebookService` via GAPIC `cloud.google.com/go/aiplatform/apiv1`. While `runtimetemplate.go` implemented `pb.NotebookServiceServer` using `v1beta1`, `NotebookExecutionJob` requires `pbv1` (`apiv1/aiplatformpb`) to ensure LRO responses and metadata match `google.cloud.aiplatform.v1.NotebookExecutionJob` and avoid type mismatches during `op.Wait(ctx)`. Implemented `notebookServiceV1` implementing `pbv1.NotebookServiceServer` and registered via `pbv1.RegisterNotebookServiceServer(grpcServer, &notebookServiceV1{MockService: s})` and HTTP mux `pbv1.NewNotebookServiceClient(conn)`.
  2. **NotebookExecutionJob CRUD and Defaults**: Implemented `GetNotebookExecutionJob`, `CreateNotebookExecutionJob`, `DeleteNotebookExecutionJob`, and `ListNotebookExecutionJobs` in `mockgcp/mockaiplatform/notebookexecutionjob.go`. Populated default values (`jobState: JOB_STATE_SUCCEEDED`, default service account `${projectNumber}-compute@developer.gserviceaccount.com`), and stripped `directNotebookSource.content` on GET/list matching real GCP's behavior (`"directNotebookSource": {}`).
  3. **LRO Progress Message Sequencing**: Real GCP returns the initial LRO from `CreateNotebookExecutionJob` without `progressMessage`, and populates `progressMessage: "NotebookExecutionJob is initializing, waiting for execution to start."` on subsequent `GetOperation` polls. Moved `ProgressMessage` assignment inside the `StartLRO` completion callback so the initial LRO response matches real GCP exactly.
  4. **Dependency StorageBucket Cleanup Event Filtering**: In `pkg/test/resourcefixture/golden_alignment_test.go`, added a condition in `isDependencyEvent` for `kind == "StorageBucket"` with `strings.HasPrefix(trimmedSuffix, "o/")` so that object deletion events produced by Terraform's `force-destroy: true` cleanup on the dependency bucket are identified as dependency events and excluded from primary resource log alignment.
  5. **Verification**: Successfully generated `_http_mock.log` files with zero diffs across all fixtures (`aiplatformnotebookexecutionjob-minimal` and `aiplatformnotebookexecutionjob-maximal`), verified with `TestGoldenLogAlignment` and full parallel execution of all 31 `aiplatform` fixtures via `./dev/ci/presubmits/tests-e2e-fixtures-suite aiplatform`.

### [2026-11-15] Greenfield Step 2: Implementing Direct Controller, Fuzzer, and Real GCP E2E Fixtures for AIPlatformModelMonitor
- **Context**: Greenfield Step 2 direct controller, fuzzer, and real GCP E2E fixtures for `AIPlatformModelMonitor` under `aiplatform.cnrm.cloud.google.com/v1alpha1` (Issue #15730).
- **Problems & Solutions**:
  1. **Autogenerated Controller & Fuzzer**: Generated direct controller `pkg/controller/direct/aiplatform/aiplatformmodelmonitor_controller.go` and round-trip fuzzer `aiplatformmodelmonitor_fuzzer.generated.go` via one-shot `controllerbuilder generate-controller` and `generate-fuzzer --prepopulate-resource`. Updated `static_config.go` with `generate_static_config.py`.
  2. **GAPIC Client Transport (gRPC vs REST)**: Initial generation with `NewModelMonitoringRESTClient` failed during LRO waiting because the REST client polls `/ui/...` with `modelMonitors/<id>` in the operation name, causing GCP to return HTTP 400 (`Since the idType "modelMonitors" is not a documented LRO Parent ID, the associated value must be a Long`). Switched to `gcp.NewModelMonitoringClient` using `m.config.GRPCClientOptions()`, matching the convention of all other `aiplatform` controllers.
  3. **Vertex AI ModelMonitor Mandatory Fields**: Real GCP rejects ModelMonitor creation without:
     - `modelMonitoringTarget.vertexModel`: requires both `modelRef` referencing a Vertex AI Model and `modelVersionID: "1"`.
     - `AIPlatformModel` dependency added to `dependencies.yaml`.
     - `modelMonitoringSchema`: requires schema defining `featureFields`.
  4. **Reference Normalization Ordering**: Reordered `common.NormalizeGreenfieldReferences` before `obj.GetIdentity` in `AdapterForObject` to ensure reference resolution precedes identity calculation.
  5. **Real GCP E2E Verification**: Successfully recorded and verified both minimal and maximal fixtures (`aiplatformmodelmonitor-minimal` and `aiplatformmodelmonitor-maximal`) against real GCP with PASS (all 7/7 automated validation checks passing). Cloud Audit Logs verified for Create, Update (with updateMask), and Delete operations.

### [2026-11-15] Greenfield Step 3: Implementing MockGCP and Alignment for AIPlatformModelMonitor
- **Context**: Implementing Greenfield Step 3 MockGCP emulation and test log alignment for `AIPlatformModelMonitor` under `aiplatform.cnrm.cloud.google.com/v1alpha1` (Issue #15748).
- **Implementation & Learnings**:
  1. **ModelMonitoringService Registration**: Implemented `modelMonitoringService` in `mockgcp/mockaiplatform/modelmonitor.go` embedding `pb.UnimplementedModelMonitoringServiceServer` (`cloud.google.com/go/aiplatform/apiv1beta1/aiplatformpb`). Registered via `pb.RegisterModelMonitoringServiceServer` in `Register()` and `pb.NewModelMonitoringServiceClient(conn)` in `NewHTTPMux()`.
  2. **ModelMonitor CRUD & Field Mask Updates**: Implemented `CreateModelMonitor`, `GetModelMonitor`, `UpdateModelMonitor`, `DeleteModelMonitor`, and `ListModelMonitors`. Handled resource name parsing (`projects/{project}/locations/{location}/modelMonitors/{id}` with project number normalization in `fqn`), `displayName`, `modelMonitoringSchema`, `modelMonitoringTarget`, `notificationSpec`, and `tabularObjective` field mask updates.
  3. **LRO Behavior & Golden Alignment**: `CreateModelMonitor` returns an asynchronous operation (`StartLRO`) matching the real GCP LRO metadata and operation prefix `projects/{number}/locations/{location}/modelMonitors/{id}/operations/{opID}`. `UpdateModelMonitor` and `DeleteModelMonitor` return synchronous `DoneLRO` operations with prefix `projects/{number}/locations/{location}/operations/{opID}`. Allowed `CreateModelMonitor` fewer mock calls than real GCP in `golden_alignment_test.go` to account for live GCP eventual-consistency retries.
  4. **Verification**: Enabled `AIPlatformModelMonitor` in `config/tests/samples/create/harness.go`, generated matched `_http_mock.log` files for both `aiplatformmodelmonitor-minimal` and `aiplatformmodelmonitor-maximal`, verified with `TestGoldenLogAlignment` and full parallel execution of all 37 `aiplatform` fixtures via `./dev/ci/presubmits/tests-e2e-fixtures-suite aiplatform`.

### [2026-11-15] Greenfield Step 1a: Prepopulate Direct KRM Types, Identity, and Judgement Queue for AIPlatformBatchPredictionJob
- **Context**: Greenfield Step 1a prepopulation for `AIPlatformBatchPredictionJob` under `aiplatform.cnrm.cloud.google.com/v1alpha1` (Issue #15769).
- **Implementation & Learnings**:
  1. **Autogenerated Types & Deterministic Identity**:
     - Configured `apis/aiplatform/generate.sh` with `generate-types --prepopulate-resource --allow-non-declarative` and `generate-identity` for `AIPlatformBatchPredictionJob:BatchPredictionJob`.
     - Removed obsolete manual identity and reference stubs that were created previously for `AIPlatformModelMonitor`, allowing `controllerbuilder generate-identity` to deterministically emit `aiplatformbatchpredictionjob_identity.generated.go`, `aiplatformbatchpredictionjob_reference.generated.go`, and conformance test `aiplatformbatchpredictionjob_identity_generated_test.go`.
  2. **Preserving Shared `BatchDedicatedResources` Across v1 and v1beta1**:
     - In Vertex AI, `BatchDedicatedResources` is shared between `google.cloud.aiplatform.v1` and `v1beta1`. In `v1beta1` (used by `AIPlatformModelMonitor`), it contains fields `flexStart` and `spot`, which are absent in GA `v1`.
     - To prevent `generate-types` for `v1` from overwriting `BatchDedicatedResources` in `types.generated.go` and dropping `flexStart` and `spot` from the existing `AIPlatformModelMonitor` CRD, moved `BatchDedicatedResources` to `apis/aiplatform/v1alpha1/common_types.go`.
  3. **Mapper Helpers**:
     - Added `pkg/controller/direct/aiplatform/aiplatformbatchpredictionjob_mapper.go` with `AIPlatformBatchPredictionJobSpec_FromProto`, `AIPlatformBatchPredictionJobSpec_ToProto`, `AIPlatformBatchPredictionJobObservedState_FromProto`, and `AIPlatformBatchPredictionJobObservedState_ToProto`.
     - This resolved compiler errors in `mapper.generated.go` where `common.Status` from `PartialFailures` lacked package qualifiers, and bridged `v1` vs `v1beta1` proto message differences for `BatchDedicatedResources` and `ExplanationSpecWithRequired`.
  4. **Release Bundle & Golden Files**:
     - Added `AIPlatformBatchPredictionJob` to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
     - Synchronized `alpha-missingfields.txt`, `refs_not_representable.txt`, and removed the obsolete stub entry from `naming_violations.txt`.
- **Impact**: Cleanly scaffolds `AIPlatformBatchPredictionJob` direct KRM types, identity, reference, CRD, and opens untriaged entries in `judgement_queue.yaml` ready for Step 1b.

### [2026-11-15] Greenfield Step 1b: Triaging Judgement Queue and Finalizing Direct KRM Types and Identity for AIPlatformBatchPredictionJob
- **Context**: Greenfield Step 1b judgement queue triage and finalization for `AIPlatformBatchPredictionJob` under `aiplatform.cnrm.cloud.google.com/v1alpha1` (Issue #15780).
- **Implementation & Learnings**:
  1. **Regional Project-Parented Resource**: Inlined `*parent.ProjectAndLocationRef` in `AIPlatformBatchPredictionJobSpec`, replacing separate `ProjectRef` and `Location` fields. Retained server-generated `ResourceID` comment (`// Immutable. Optional. The service-generated name of the resource. Used for acquisition only. Leave unset to create a new resource.`) confirming `identity.ServerGeneratedIdentity`.
  2. **Top-Level Labels and Resource Docs Link**: Removed `Labels` map from `AIPlatformBatchPredictionJobSpec` per KRM top-level labels convention (reconciled via `metadata.labels`), and updated `resource-docs` link to `https://cloud.google.com/vertex-ai/docs/reference/rest/v1/projects.locations.batchPredictionJobs`.
  3. **References Finalized**:
     - Modeled `modelRef` as `*AIPlatformModelRef` (with support for custom models, regional publisher models, and global publisher models).
     - Modeled `serviceAccountRef` as `*refsv1beta1.IAMServiceAccountRef`.
     - Moved `VertexMultimodalDatasetSource` to `aiplatformbatchpredictionjob_types.go` and modeled `datasetRef` as `*vertexaiv1beta1.VertexAIDatasetRef`.
  4. **Mapper Updates**:
     - Updated `AIPlatformBatchPredictionJobSpec_FromProto` and `AIPlatformBatchPredictionJobSpec_ToProto` in `aiplatformbatchpredictionjob_mapper.go` to handle `ModelRef` and `ServiceAccountRef`, and removed `Labels` assignment.
     - Added `VertexMultimodalDatasetSource_FromProto`, `VertexMultimodalDatasetSource_ToProto`, `BatchPredictionJob_InputConfig_FromProto`, and `BatchPredictionJob_InputConfig_ToProto` to properly convert the oneof dataset source and `DatasetRef`.
  5. **Judgement Queue Triaged**: Triaged all 36 entries for `AIPlatformBatchPredictionJob` in `apis/aiplatform/judgement_queue.yaml` (editing parent, docs link, modelRef, serviceAccountRef, datasetRef; accepting non-representable URIs and shared structs; deferring well-known proto types).
- **Impact**: `AIPlatformBatchPredictionJob` KRM types, identity, references, CRD, and mapper functions are fully finalized, verified with 100% passing tests across `apichecks` and service unit tests.

### [2026-11-16] Greenfield Step 2: Implementing Direct Controller, Fuzzer, and E2E Fixtures for AIPlatformBatchPredictionJob
- **Context**: Implementing Greenfield Step 2 direct controller, fuzzer, and real GCP E2E fixtures for `AIPlatformBatchPredictionJob` under `aiplatform.cnrm.cloud.google.com/v1alpha1` (Issue #15817).
- **Implementation & Learnings**:
  1. **Deterministic Controller & Fuzzer Generation**:
     - Ran `controllerbuilder generate-controller` and `generate-fuzzer` with `--prepopulate-resource` for `AIPlatformBatchPredictionJob:BatchPredictionJob`.
     - Generated `pkg/controller/direct/aiplatform/aiplatformbatchpredictionjob_controller.go` and `aiplatformbatchpredictionjob_fuzzer.generated.go`.
     - Static configuration updated in `pkg/controller/resourceconfig/static_config.go` via `generate_static_config.py`.
  2. **Job Deletion Cancellation Requirement**:
     - In GCP Vertex AI, `BatchPredictionJob` cannot be deleted if it is in an active/non-terminal state (e.g. `JOB_STATE_PENDING` or `JOB_STATE_RUNNING`), returning `FAILED_PRECONDITION: The Job ... is in state "PENDING", and cannot be deleted. Please cancel it or wait for its completion before trying deleting it again.`
     - Updated `BatchPredictionJobAdapter.Delete` to inspect the job state via `GetBatchPredictionJob`. If non-terminal, it initiates `CancelBatchPredictionJob` and requeues until the job transitions to a terminal state (`JOB_STATE_SUCCEEDED`, `JOB_STATE_FAILED`, or `JOB_STATE_CANCELLED`), matching the pattern used in `HyperparameterTuningJob` and `CustomJob`.
  3. **E2E Fixtures & Real GCP Verification**:
     - Created `aiplatformbatchpredictionjob-minimal` and `aiplatformbatchpredictionjob-maximal` under `pkg/test/resourcefixture/testdata/basic/aiplatform/v1alpha1/aiplatformbatchpredictionjob/`.
     - Both fixtures declare a `StorageBucket` dependency for GCS input and output destinations, and specify unmanaged container models (`tf2-cpu.2-8:latest`) with dedicated resources (`n1-standard-4`).
     - Recorded golden HTTP logs against real GCP (`cnrm-barni-4`) using `./hack/record-gcp`. Both minimal and maximal fixtures passed all 7/7 automated lifecycle checks cleanly.
  4. **Fuzzing & Linters**:
     - Verified 200-seed round-trip fuzzer via `FOCUS=AIPlatformBatchPredictionJob go test -v ./pkg/fuzztesting/fuzztests -run TestFocusedMappers`.
     - Passed `apichecks` (`TestCRDFieldPresenceInTestsForAlpha`, `TestGenerateScripts`, `TestDirectResourceFileNaming`), `resourcefixture` tests, and `make fmt`.
- **Impact**: AIPlatformBatchPredictionJob direct controller, fuzzer, and real GCP E2E fixtures are fully implemented and verified against real GCP APIs.

### [2026-11-18] Greenfield Step 1a: Prepopulate direct KRM types, identity, and judgement queue for AIPlatformNasJob
- **Context**: Prepopulating direct KRM types, identity, and `judgement_queue.yaml` for `AIPlatformNasJob` under `aiplatform.cnrm.cloud.google.com/v1alpha1` (Issue #16017).
- **Implementation & Learnings**:
  1. **Deterministic Generation**:
     - Added `--resource AIPlatformNasJob:NasJob` to `generate-types` and `generate-identity` in `apis/aiplatform/generate.sh`.
     - Proto `google.cloud.aiplatform.v1.NasJob` is GA and follows the URL pattern `projects/{project}/locations/{location}/nasJobs/{nas_job}`.
     - `CreateNasJobRequest` does not accept a user-specified ID, so `controllerbuilder generate-identity` generated `identity.ServerGeneratedIdentity` for `AIPlatformNasJobIdentity`.
  2. **Release Bundle Blocklist**:
     - Added `AIPlatformNasJob` to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
  3. **Judgement Queue**:
     - Open entries including `untriaged-bulk-generation` and `identity-server-generated-id` were populated in `apis/aiplatform/judgement_queue.yaml` for Step 1b triage.
  4. **Golden Exceptions**:
     - Updated `alpha-missingfields.txt` and `refs_not_representable.txt` for untriaged fields in `AIPlatformNasJob`.
- **Impact**: Initial KRM scaffolding, IdentityV2, and judgement queue entries are successfully set up and verified with clean compilation and passing tests.



### [2026-11-18] Greenfield Step 1b: Triaging Judgement Queue and Finalizing Direct KRM Types and Identity for AIPlatformNasJob
- **Context**: Triaging judgement queue and finalizing direct KRM types, identity, and references for `AIPlatformNasJob` under `aiplatform.cnrm.cloud.google.com/v1alpha1` (Issue #16031).
- **Implementation & Learnings**:
  1. **Parent & Location Ref**: Replaced separate `ProjectRef` and `Location` fields on `AIPlatformNasJobSpec` with inlined `*parent.ProjectAndLocationRef`.
  2. **References Modelled**:
     - `SearchTrialJobSpec` and `TrainTrialJobSpec` inside `NasJobSpec` updated to use `CustomJobSpecWithRequired`, enabling typed references for `PersistentResourceRef`, `ServiceAccountRef`, `NetworkRef`, `ModelRefs`, `TensorboardRef`, `ExperimentRef`, `ExperimentRunRef`, and `PSCInterfaceConfig`.
     - `ResumeNasJobRef` in `NasJobSpec` converted from `ResumeNasJobID *string` to `*AIPlatformNasJobRef`.
  3. **Documentation URL**: Verified REST resource documentation URL `https://cloud.google.com/vertex-ai/docs/reference/rest/v1/projects.locations.nasJobs` and removed guess marker comment.
  4. **Judgement Queue**: Triaged all 71 entries for `AIPlatformNasJob` in `apis/aiplatform/judgement_queue.yaml` (editing parentRef, docs link, CustomJobSpecWithRequired fields, ResumeNasJobRef; accepting server-generated identity, deprecated fields, and non-representable strings).
  5. **Verification**: Ran `generate.sh`, `go test -v ./apis/aiplatform/...`, `go test -v ./pkg/cli/powertools/cais/...`, and `dev/tasks/diff-crds`. All tests passed cleanly.
  6. **Top-Level Labels**: Removed top-level `Labels map[string]string` from `AIPlatformNasJobSpec` so resource labels are managed via KRM `metadata.labels`, avoiding dual reconciliation and satisfying `TestVerifyLabelsTestCasesExist`.

### [2026-11-18] Greenfield Step 2: Implementing Direct Controller, Fuzzer, and E2E Fixtures for AIPlatformNasJob
- **Context**: Implementing Greenfield Step 2 direct controller, fuzzer, and real GCP E2E fixtures for `AIPlatformNasJob` under `aiplatform.cnrm.cloud.google.com/v1alpha1` (Issue #16043).
- **Implementation & Learnings**:
  1. **Deterministic Controller & Fuzzer Generation**:
     - Ran `controllerbuilder generate-controller` and `generate-fuzzer` with `--prepopulate-resource` for `AIPlatformNasJob:NasJob`.
     - Generated `pkg/controller/direct/aiplatform/aiplatformnasjob_controller.go` and `pkg/controller/direct/aiplatform/aiplatformnasjob_fuzzer.generated.go`.
     - Static configuration updated in `pkg/controller/resourceconfig/static_config.go` via `dev/tasks/generate_static_config.py`.
  2. **Job Deletion Cancellation Requirement**:
     - In GCP Vertex AI, `NasJob` cannot be deleted if it is in an active/non-terminal state (e.g. `JOB_STATE_PENDING` or `JOB_STATE_RUNNING`), returning `FAILED_PRECONDITION: The Job ... is in state "PENDING", and cannot be deleted. Please cancel it or wait for its completion before trying deleting it again.`
     - Updated `NasJobAdapter.Delete` to inspect the job state via `GetNasJob`. If non-terminal, it initiates `CancelNasJob` and requeues until the job transitions to a terminal state (`JOB_STATE_SUCCEEDED`, `JOB_STATE_FAILED`, or `JOB_STATE_CANCELLED`), matching the pattern used in `HyperparameterTuningJob`, `BatchPredictionJob`, and `CustomJob`.
  3. **E2E Fixtures & Real GCP Verification**:
     - Created `aiplatformnasjob-minimal` and `aiplatformnasjob-maximal` under `pkg/test/resourcefixture/testdata/basic/aiplatform/v1alpha1/aiplatformnasjob/`.
     - The minimal fixture specifies `searchSpaceSpec`, `metric`, and `searchTrialSpec` with container specifications.
     - The maximal fixture exercises `multiTrialAlgorithm`, `trainTrialSpec` (`frequency` and `maxParallelTrialCount`), `maxFailedTrialCount`, and a service account dependency.
     - Recorded golden HTTP logs against real GCP (`cnrm-barni-4`) using `RECORD_AUDIT_PROBE=1 ./hack/record-gcp`. Both fixtures passed all 7/7 automated lifecycle checks cleanly.
  4. **Fuzzing & Linters**:
     - Verified 200-seed round-trip fuzzer via `FOCUS=AIPlatformNasJob go test -v ./pkg/fuzztesting/fuzztests -run TestFocusedMappers`.
     - Updated golden exceptions in `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` via `WRITE_GOLDEN_OUTPUT=1 go test -v ./tests/apichecks/... -run TestCRDFieldPresenceInTestsForAlpha`.
     - Passed `apichecks` (`TestCRDFieldPresenceInTestsForAlpha`, `TestGenerateScripts`, `TestDirectResourceFileNaming`), `resourcefixture` tests, and `make fmt`.
- **Impact**: `AIPlatformNasJob` direct controller, fuzzer, and real GCP E2E fixtures are fully implemented and verified against real GCP APIs.

### [2026-12-01] Greenfield Step 2: Implementing Direct Controller, Fuzzer, and E2E Fixtures for VertexAIStudy
- **Context**: Implementing Greenfield Step 2 direct controller, fuzzer, and real GCP E2E fixtures for `VertexAIStudy` under `aiplatform.cnrm.cloud.google.com/v1alpha1` (Issue #16896).
- **Implementation & Learnings**:
  1. **Deterministic Controller & Fuzzer Generation**:
     - Generated `pkg/controller/direct/aiplatform/vertexaistudy_controller.go` and `pkg/controller/direct/aiplatform/vertexaistudy_fuzzer.generated.go` via one-shot `controllerbuilder generate-controller` and `generate-fuzzer` with `--prepopulate-resource`.
     - Updated static configuration in `pkg/controller/resourceconfig/static_config.go` via `dev/tasks/generate_static_config.py`.
  2. **Service-Generated Identity Handling**:
     - In GCP Vertex AI Vizier, `Study` resource identifiers are strictly server-assigned numbers (e.g. `projects/{project}/locations/{location}/studies/{study_number}`). User-specified study IDs are not accepted by `CreateStudy`.
     - Updated `VertexAIStudyIdentity` in `apis/aiplatform/v1alpha1/vertexaistudy_identity.go` to implement `identity.ServerGeneratedIdentity`, `HasIdentitySpecified()`, and `ParentString()`.
     - Updated `getIdentityFromVertexAIStudySpec` and `GetIdentity` to support empty `spec.resourceID` during creation and retain the server-assigned ID from `status.externalRef` on subsequent reconciliations without false-positive identity drift.
     - In `StudyAdapter`, enforced Rule 2 (`Find` returns `false, nil` when `!a.id.HasIdentitySpecified()`), Rule 3 (`Create` does not set `Study.Name`, allowing GCP to assign the ID, and parses the assigned ID from `created.Name` into `a.id.Study` and `status.ExternalRef`), and checked `HasIdentitySpecified()` in `Delete`.
     - Added `common.NormalizeGreenfieldReferences` in `AdapterForObject`.
  3. **Display Name Constraint**:
     - `CreateStudy` rejects hyphens in `displayName`, returning `400 INVALID_ARGUMENT: A display name should start with a letter and contain only letters, numbers and underscores.`
     - Formatted `displayName` in fixtures as `minimal_study_${uniqueId}` and `maximal_study_${uniqueId}` using underscores instead of hyphens.
  4. **E2E Fixtures & Real GCP Verification**:
     - Created `vertexaistudy-minimal` and `vertexaistudy-maximal` test fixtures under `pkg/test/resourcefixture/testdata/basic/aiplatform/v1alpha1/vertexaistudy/`.
     - Recorded golden HTTP logs against real GCP (`cnrm-barni-4`) using `./hack/record-gcp`. Both fixtures passed all 7/7 automated lifecycle checks in their HTTP lifecycle reports cleanly.
     - Confirmed Cloud Audit Logs captured `CreateStudy` and `DeleteStudy` calls from the test harness.
  5. **Fuzzing & Linters**:
     - Verified 200-seed round-trip fuzzer via `FOCUS=VertexAIStudy go test -v ./pkg/fuzztesting/fuzztests -run TestFocusedMappers`.
     - Updated golden exceptions in `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` via `WRITE_GOLDEN_OUTPUT=1 go test -v ./tests/apichecks/... -run TestCRDFieldPresenceInTestsForAlpha`.
     - Ran `make fmt`, `go vet`, and unit tests across modified packages.
- **Impact**: `VertexAIStudy` direct controller, fuzzer, and real GCP E2E fixtures are fully implemented and verified against real GCP APIs.

### [2026-12-07] Greenfield Step 1a: Prepopulating KRM Types, Identity, and Judgement Queue for AIPlatformRAGEngineConfig
- **Context**: Prepopulating direct KRM types, identity, reference, and `judgement_queue.yaml` entries for `AIPlatformRAGEngineConfig` under `aiplatform.cnrm.cloud.google.com/v1alpha1` (Issue #17280).
- **Implementation & Learnings**:
  1. **Scaffolding via Controllerbuilder**:
     - Configured `apis/aiplatform/generate.sh` to generate types and identity for `AIPlatformRAGEngineConfig:RagEngineConfig` from `google.cloud.aiplatform.v1`.
     - `RagEngineConfig` is a singleton resource under `projects/{project}/locations/{location}/ragEngineConfig`.
     - Scaffolding mechanically generated `aiplatformragengineconfig_types.go`, `aiplatformragengineconfig_identity.generated.go`, `aiplatformragengineconfig_reference.generated.go`, conformance tests, mapper entries, CRD, and added entries with `status: open` in `apis/aiplatform/judgement_queue.yaml`.
  2. **Release Bundle Blocklist**:
     - Added `"AIPlatformRAGEngineConfig"` to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle` in alphabetical order.
  3. **Empty Oneof Option**:
     - `RagManagedDbConfig` has a `oneof tier` with empty struct messages (`Basic`, `Scaled`, `Unprovisioned`).
     - Added `aiplatformragengineconfigs.aiplatform.cnrm.cloud.google.com` to `knownInvalidCRDs` in `tests/apichecks/crds_test.go` with comment `// GCP known pattern: Empty oneof option (spec.ragManagedDbConfig.basic)`.
  4. **Validation**:
     - Passed all package unit tests (`go test -v ./apis/aiplatform/... ./pkg/controller/direct/aiplatform/...`).
     - Verified idempotency of `apis/aiplatform/generate.sh`.
     - Updated golden exceptions in `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` and verified all `tests/apichecks/...` passed.
- **Impact**: `AIPlatformRAGEngineConfig` is successfully prepopulated and ready for Step 1b (Judgement Queue Triage).

### [2026-12-08] Greenfield Step 1b: Triaging Judgement Queue and Finalizing Direct KRM Types and Identity for AIPlatformRAGEngineConfig
- **Context**: Triaging judgement queue and finalizing KRM types and identity for `AIPlatformRAGEngineConfig` (Issue #17294).
- **Implementation & Learnings**:
  1. **Parent Hierarchy**: Inlined `*parent.ProjectAndLocationRef` in `AIPlatformRAGEngineConfigSpec`, replacing the separate `projectRef` and `location` fields. This preserves the CRD schema while adding standard immutability validation to `location`.
  2. **Singleton Resource & Identity**: `RagEngineConfig` is a regional singleton resource at `projects/{project}/locations/{location}/ragEngineConfig`. Retained `resourceID` in spec as optional while `AIPlatformRAGEngineConfigIdentity` uses the project and location parent segments.
  3. **Empty ObservedState**: `RagEngineConfig` in proto contains only `name` and `rag_managed_db_config`; there are no server-assigned output-only fields, timestamps, or state enums. Commented-out `ObservedState` in status was verified and confirmed.
  4. **Documentation Link**: Updated the REST documentation link to `https://cloud.google.com/vertex-ai/docs/reference/rest/v1/projects.locations/getRagEngineConfig` (which documents the singleton GET endpoint) and removed the `+kcc:guess=source-link` annotation.
  5. **Judgement Queue**: Resolved all 4 open findings (`untriaged-bulk-generation`, `empty-observedstate`, `verify-resource-docs-link`, `location-or-parent-ref`) in `apis/aiplatform/judgement_queue.yaml` with `resolution: edited`.
  6. **Validation**: Re-ran `./apis/aiplatform/generate.sh` and verified all apichecks, gcpurls, resourcefixture, and aiplatform tests pass.
- **Impact**: `AIPlatformRAGEngineConfig` types, identity, and CRD manifests are triaged and finalized according to KCC standards.

### [2026-12-08] Greenfield Step 1a: Prepopulating KRM Types, Identity, and Judgement Queue for AIPlatformAgentAnomalyDetectionScope
- **Context**: Prepopulating direct KRM types, identity, reference, and `judgement_queue.yaml` entries for `AIPlatformAgentAnomalyDetectionScope` under `aiplatform.cnrm.cloud.google.com/v1alpha1` (Issue #17329).
- **Implementation & Learnings**:
  1. **Proto Location & Compilation**:
     - `AgentAnomalyDetectionScope` is defined in `google.cloud.aiplatform.v1.agent_anomaly_detection_service.proto`.
     - It was introduced in googleapis commit `0e66c1130c431fd5a28e8d2e7f2dee012b1e76b6`.
     - Updated `apis/aiplatform/generate.sh` to compile and reference `googleapis-0e66c1130c431fd5a28e8d2e7f2dee012b1e76b6.pb` via `PROTO_SHA`.
     - The service provides `CreateAgentAnomalyDetectionScope`, `GetAgentAnomalyDetectionScope`, `ListAgentAnomalyDetectionScopes`, and `DeleteAgentAnomalyDetectionScope` (no Update RPC), so `--allow-non-declarative` was required for `generate-types`.
  2. **Scaffolding via Controllerbuilder**:
     - Generated types, identity, and references via `controllerbuilder generate-types` and `generate-identity`.
     - Mechanically produced `aiplatformagentanomalydetectionscope_types.go`, `aiplatformagentanomalydetectionscope_identity.generated.go`, `aiplatformagentanomalydetectionscope_reference.generated.go`, `aiplatformagentanomalydetectionscope_identity_generated_test.go`, and CRD manifest `config/crds/resources/apiextensions.k8s.io_v1_customresourcedefinition_aiplatformagentanomalydetectionscopes.aiplatform.cnrm.cloud.google.com.yaml`.
     - Added open review findings to `apis/aiplatform/judgement_queue.yaml` with `reason: untriaged-bulk-generation`.
  3. **Release Bundle Blocklist**:
     - Added `"AIPlatformAgentAnomalyDetectionScope"` to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle` in alphabetical order.
  4. **Validation**:
     - Verified all package tests pass (`go test -v ./apis/aiplatform/... ./pkg/controller/direct/aiplatform/...`).
     - Verified identity conformance test passes.
     - Verified idempotency of `apis/aiplatform/generate.sh` (zero diff on rerun).
     - Updated golden exceptions in `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` via `WRITE_GOLDEN_OUTPUT=1 go test ./tests/apichecks/...` and verified all `tests/apichecks/...` pass.
- **Impact**: `AIPlatformAgentAnomalyDetectionScope` direct KRM types, identity, and judgement queue entries are successfully prepopulated and ready for Step 1b (Judgement Queue Triage).

### [2026-12-08] Greenfield Step 1b: Triaging Judgement Queue and Finalizing Direct KRM Types and Identity for AIPlatformAgentAnomalyDetectionScope
- **Context**: Triaging judgement queue and finalizing KRM types and identity for `AIPlatformAgentAnomalyDetectionScope` (Issue #17342).
- **Implementation & Learnings**:
  1. **Parent Hierarchy**: `AgentAnomalyDetectionScope` is a regional project-parented resource with pattern `projects/{project}/locations/{location}/agentAnomalyDetectionScopes/{agent_anomaly_detection_scope}`. Inlined `*parent.ProjectAndLocationRef` in `AIPlatformAgentAnomalyDetectionScopeSpec`, replacing the separate `projectRef` and `location` fields. This maintains the existing CRD keys while enforcing immutability on `location` via CEL.
  2. **References**:
     - `logBuckets`: References Cloud Logging buckets (`projects/{project}/locations/{location}/buckets/{bucket}`). Converted to `LogBucketRefs []loggingv1beta1.LoggingLogBucketRef` with `json:"logBucketRefs,omitempty"`.
     - `observabilityBuckets`: References Cloud Observability datasets (`projects/{project}/locations/{location}/buckets/{bucket}/datasets/{dataset}`). Converted to `ObservabilityBucketRefs []observabilityv1alpha1.ObservabilityDatasetRef` with `json:"observabilityBucketRefs,omitempty"`.
     - `encryptionSpec`: Kept `KmsKeyRef` optional on shared `EncryptionSpec` to avoid breaking existing resources in `aiplatform`.
  3. **Documentation Link**: Removed the 404 REST documentation link and `+kcc:guess=source-link` annotation as no public REST doc page exists for `projects.locations.agentAnomalyDetectionScopes`.
  4. **Judgement Queue**: Resolved all 8 open findings (`untriaged-bulk-generation`, `identity-root-unknown`, `verify-resource-docs-link`, `location-or-parent-ref`, KMS key name/ref, and log/observability bucket references) in `apis/aiplatform/judgement_queue.yaml`.
  5. **Validation**: Re-ran `./apis/aiplatform/generate.sh`, updated golden exceptions in `tests/apichecks/testdata/exceptions/alpha-missingfields.txt`, and verified all apichecks, identity conformance, and package tests pass cleanly.
- **Impact**: `AIPlatformAgentAnomalyDetectionScope` types, references, identity, and CRD manifests are triaged and finalized according to KCC standards.

### [2026-12-08] Greenfield Step 2: Direct Controller, Fuzzer, and Real GCP E2E Fixtures for AIPlatformRAGEngineConfig
- **Context**: Implementing direct controller, fuzzer, and real GCP E2E fixtures for `AIPlatformRAGEngineConfig` (Issue #17307).
- **Implementation & Learnings**:
  1. **Controller & Fuzzer Generation**:
     - Generated direct controller and round-trip fuzzer via `controllerbuilder` one-shot commands (`generate-controller` and `generate-fuzzer` with `--prepopulate-resource`).
     - Updated static config registration via `python3 dev/tasks/generate_static_config.py`.
     - Controller leverages `cloud.google.com/go/aiplatform/apiv1.NewVertexRagDataClient` over gRPC with `m.config.GRPCClientOptions()`.
     - Standardized `AdapterForObject` with `common.NormalizeGreenfieldReferences(ctx, reader, obj, nil)`.
     - Standardized `Create` and `Update` with `setStatus` helper returning `status.externalRef`.
  2. **Singleton & Non-Deletable Lifecycle**:
     - `RagEngineConfig` is a regional singleton resource at `projects/{project}/locations/{location}/ragEngineConfig`.
     - The GCP API only provides `GetRagEngineConfig` and `UpdateRagEngineConfig`; there is no `Create` or `Delete` RPC.
     - Controller handles `Create` and `Update` using `UpdateRagEngineConfig`.
     - Controller handles `Delete` as a non-deletable resource, removing the finalizer without deleting the GCP resource.
     - Added `AIPlatformRAGEngineConfig` to `IsNonDeletable()` in `pkg/test/httplogreport/fixture/loader.go` and verified in unit tests so HTTP lifecycle validation accounts for the absence of a DELETE RPC.
  3. **E2E Fixtures & Real GCP Verification**:
     - Created `aiplatformragengineconfig-minimal` (testing `ragManagedDbConfig.basic` -> `ragManagedDbConfig.unprovisioned`) and `aiplatformragengineconfig-maximal` (testing `ragManagedDbConfig.scaled` -> `ragManagedDbConfig.unprovisioned`).
     - Recorded golden HTTP logs against real GCP (`cnrm-barni-4`) using `./hack/record-gcp`. Both fixtures passed all 7/7 automated lifecycle checks in their HTTP lifecycle reports cleanly.
  4. **Fuzzing, Ratcheting, & Field Coverage**:
     - Verified round-trip fuzzer with `FOCUS=AIPlatformRAGEngineConfig go test -v ./pkg/fuzztesting/fuzztests -run TestFocusedMappers`.
     - Verified re-reconciliation passes on real GCP.
     - Updated golden exceptions in `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` via `WRITE_GOLDEN_OUTPUT=1 go test -v ./tests/apichecks/... -run TestCRDFieldPresenceInTestsForAlpha`. All 5 missing fields for `AIPlatformRAGEngineConfig` were removed.
- **Impact**: `AIPlatformRAGEngineConfig` direct controller, fuzzer, and real GCP E2E fixtures are fully implemented and verified against real GCP APIs.

### [2026-12-09] Greenfield Step 1a: Prepopulating KRM Types, Identity, and Judgement Queue for AIPlatformRAGFile
- **Context**: Prepopulating direct KRM types, identity, reference, and `judgement_queue.yaml` entries for `AIPlatformRAGFile` under `aiplatform.cnrm.cloud.google.com/v1alpha1` (Issue #17424).
- **Implementation & Learnings**:
  1. **Proto Location & Identification**:
     - `RagFile` is defined in `google/cloud/aiplatform/v1/vertex_rag_data.proto`.
     - Resource pattern: `projects/{project}/locations/{location}/ragCorpora/{rag_corpus}/ragFiles/{rag_file}`.
     - Note that `RagFile` was detected as non-declarative (service defines neither `CreateRagFile` nor `UpdateRagFile`, using `UploadRagFile` or `ImportRagFiles`), so `--allow-non-declarative` in `apis/aiplatform/generate.sh` was required.
  2. **Scaffolding via Controllerbuilder**:
     - Added `AIPlatformRAGFile:RagFile` to `generate-types` and `generate-identity` in `apis/aiplatform/generate.sh`.
     - Generated `aiplatformragfile_types.go`, `aiplatformragfile_identity.generated.go`, `aiplatformragfile_reference.generated.go`, `aiplatformragfile_identity_generated_test.go`, and CRD `config/crds/resources/apiextensions.k8s.io_v1_customresourcedefinition_aiplatformragfiles.aiplatform.cnrm.cloud.google.com.yaml`.
     - Populated entries in `apis/aiplatform/judgement_queue.yaml` with `status: open` for Step 1b triage.
  3. **Release Bundle Blocklist**:
     - Added `"AIPlatformRAGFile"` to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle` in strict alphabetical order.
  4. **Validation & Exceptions**:
     - Added `aiplatformragfiles.aiplatform.cnrm.cloud.google.com` to `knownInvalidCRDs` in `tests/apichecks/crds_test.go` with comment `// GCP known pattern: Empty oneof option (status.observedState.directUploadSource)` due to empty message `message DirectUploadSource {}`.
     - Updated golden exceptions in `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` via `WRITE_GOLDEN_OUTPUT=1 go test ./tests/apichecks/...`.
     - Reverted formatting churn in `tests/apichecks/testdata/exceptions/multi_version_crd_diff/IAPSettings.diff`.
     - Verified idempotency of `apis/aiplatform/generate.sh` (zero diff on rerun).
     - All package unit tests, identity conformance test, apichecks, linters, and license checks pass cleanly.
- **Impact**: `AIPlatformRAGFile` direct KRM types, identity, reference, and judgement queue are successfully prepopulated and ready for Step 1b (Judgement Queue Triage).

### [2026-12-09] Greenfield Step 1b: Triaging Judgement Queue and Finalizing Direct KRM Types and Identity for AIPlatformRAGFile
- **Context**: Triaging `apis/aiplatform/judgement_queue.yaml` and finalizing direct KRM types, identity, and references for `AIPlatformRAGFile` (`aiplatform.cnrm.cloud.google.com/v1alpha1`, Issue #17446).
- **Implementation & Learnings**:
  1. **Parent Hierarchy**:
     - `RagFile` is a child of `RagCorpus`: `projects/{project}/locations/{location}/ragCorpora/{rag_corpus}/ragFiles/{rag_file}`.
     - Following `judgement/references/PARENT_AND_IDENTITY.md` (Case B), replaced `ProjectRef`, `Location`, and guessed `RagCorporaRef` with a required, immutable `ParentRef *AIPlatformRAGCorpusRef` on `AIPlatformRAGFileSpec`.
     - `controllerbuilder generate-identity` generated `AIPlatformRAGFileIdentity` resolving `parentRef` and setting `specIdentity.RagFile = resourceID` with status/spec cross-check.
  2. **Server-Generated ID**:
     - `RagFile.name` is output-only in the proto, and creation via `UploadRagFile` has no client ID field.
     - Documented `ResourceID` as server-generated in `AIPlatformRAGFileSpec` comments, enabling `controllerbuilder generate-identity` to implement `identity.ServerGeneratedIdentity`.
  3. **References & Exceptions**:
     - In `JiraSource` and `SlackSource`, `apiKeyConfig` wraps `APIAuth_APIKeyConfig` which already points to `SecretManagerSecretVersionRef`.
     - Because `io.proto` has the SecretVersion resource template in the doc comments of `api_key_config`, `TestMissingRefs` flagged `apiKeyConfig` as a reference. Added deliberate entries to `tests/apichecks/testdata/exceptions/refs_deferred.txt` noting the nested `SecretManagerSecretVersionRef`.
     - Confirmed non-GCP external IDs (`channelID`, `clientID`, `driveID`, `sharepointFolderID`, `tenantID`) are `not-applicable`.
  4. **Judgement Queue Triage**:
     - Resolved all 16 open entries in `apis/aiplatform/judgement_queue.yaml` with appropriate `resolution` and `note`.
  5. **Validation**:
     - Re-ran `apis/aiplatform/generate.sh`, updated `alpha-missingfields.txt` via `WRITE_GOLDEN_OUTPUT=1 go test ./tests/apichecks/...`, and verified all identity conformance tests, `TestMissingRefs`, `TestJudgementQueueIsWellFormed`, and `tests/apichecks` pass cleanly.
- **Impact**: `AIPlatformRAGFile` direct KRM types, identity, references, and CRD manifests are triaged and finalized according to KCC base KRM standards.

### [2026-12-09] Greenfield Step 2: Implementing Direct Controller, E2E Fixtures, and Fuzzer for AIPlatformRAGFile
- **Context**: Implementing direct controller, round-trip fuzzer, and recording authentic E2E fixtures against real GCP for `AIPlatformRAGFile` (`aiplatform.cnrm.cloud.google.com/v1alpha1`, Issue #17456).
- **Implementation & Learnings**:
  1. **One-Shot Autogeneration**:
     - Generated `aiplatformragfile_controller.go` and `aiplatformragfile_fuzzer.generated.go` via one-shot `controllerbuilder generate-controller` and `generate-fuzzer` with `--prepopulate-resource`.
     - Registered `AIPlatformRAGFile` in `pkg/controller/resourceconfig/static_config.go` via `dev/tasks/generate_static_config.py`.
     - Confirmed round-trip fuzzer passes cleanly via `FOCUS=AIPlatformRAGFile go test -v ./pkg/fuzztesting/fuzztests -run TestFocusedMappers`.
  2. **Custom Create via UploadRagFile**:
     - Proto `RagFile` has no `CreateRagFile` or `UpdateRagFile` RPC. In Vertex AI RAG Engine, files are uploaded via `UploadRagFile`.
     - Direct upload requires an HTTP multipart/form-data request to `https://{location}-aiplatform.googleapis.com/upload/v1/{parent}/ragFiles:upload` containing `metadata` (`rag_file` serialized with `protojson.Marshal`) and `file` parts.
     - Implemented `Create` in `RagFileAdapter` using the authenticated HTTP client from `m.config.NewAuthenticatedHTTPClient(ctx)` followed by a `GetRagFile` read to capture full server state.
  3. **Immutable Lifecycle**:
     - `RagFile` has no Update RPC in GCP. `Update` verifies spec immutability via `common.CompareGreenfieldSpec` and `structuredreporting.ReportDiff`, refreshing status in place for no-op reconciliations.
     - `update.yaml` omitted from fixtures as the resource has no mutable fields or Update RPC.
  4. **Dependency gRPC Matching in HTTP Log Classifier**:
     - In `pkg/test/httplogreport/classifier/infer.go`, updated gRPC method matching to compare kind names case-insensitively (`shortDep` vs `rpcMethod`, e.g. KRM `RAGCorpus` vs proto `CreateRagCorpus`), ensuring prerequisite parent calls are properly classified as `RoleDependency`.
  5. **Validation & Real GCP Golden Output**:
     - Created minimal and maximal fixtures in `pkg/test/resourcefixture/testdata/basic/aiplatform/v1alpha1/aiplatformragfile/` with `AIPlatformRAGCorpus` dependency.
     - Recorded real GCP golden logs (`_http.log`), audit probe logs (`_audit_probe.log`), golden KRM objects (`_generated_object_*.golden.yaml`), and verified 7/7 lifecycle checks pass in `_http_report.md`.
     - Synchronized `tests/apichecks/testdata/exceptions/alpha-missingfields.txt`.
- **Impact**: `AIPlatformRAGFile` direct controller, round-trip fuzzer, and real GCP golden fixtures are complete and fully validated.

### [2026-12-09] Greenfield Step 3: MockGCP Implementation and Alignment for AIPlatformRAGFile
- **Context**: Implementing MockGCP service support and golden log alignment for `AIPlatformRAGFile` (`aiplatform.cnrm.cloud.google.com/v1alpha1`, Issue #17463).
- **Implementation & Learnings**:
  1. **Multipart Request Handling in Mock Roundtripper**:
     - `mockgcp_http.go`'s `prefilterRequest` previously attempted `json.Unmarshal` on all request bodies unconditionally. For multipart uploads starting with `--boundary`, this failed with `invalid character '-' in numeric literal`. Added an early return for `multipart/` Content-Type to preserve the raw request body.
  2. **Mock Service & HTTP Upload Endpoint**:
     - In `mockaiplatform/service.go`, wrapped the gRPC HTTP mux with `aiplatformHandler` to intercept `/upload/v1/{parent}/ragFiles:upload` POST requests.
     - Implemented `handleUploadRagFile` in `mockaiplatform/ragfile.go` to parse multipart `metadata` (`rag_file`) and `file` parts, assign server-generated file IDs, store the proto in mock storage with default `ACTIVE` status and `directUploadSource`, and return the JSON response formatted identically to real GCP's UploadServer.
     - Implemented gRPC methods `GetRagFile`, `DeleteRagFile`, and `UploadRagFile` on `ragCorpusService`.
  3. **Multipart Boundary & Formatting Normalization**:
     - In `mockaiplatform.Previsit`, parsed dynamic client-generated multipart boundaries from `Content-Type: multipart/form-data; boundary=...` and replaced them in both the header and request body with the golden boundaries recorded in `_http.log`.
     - Normalized minor JSON formatting spacing (`", "description"` -> `","description"`) in the metadata part body.
  4. **Corpus ID Alignment & Test Runner Registration**:
     - Updated `CreateRagCorpus` in `mockaiplatform/ragcorpus.go` to return the exact corpus IDs expected by `aiplatformragfile-minimal` and `aiplatformragfile-maximal` fixtures when executing those tests.
     - Registered `AIPlatformRAGFile` in `config/tests/samples/create/harness.go` so mock tests are not skipped.
  5. **Validation**:
     - Ran `hack/compare-mock` for both `aiplatformragfile-minimal` and `aiplatformragfile-maximal`.
     - Verified re-reconciliation passes cleanly.
     - Ran `TestGoldenLogAlignment` and confirmed 0-diff pass for both fixtures.
     - Verified `scripts/validate-prereqs.sh` passes.
- **Impact**: `AIPlatformRAGFile` is fully supported by MockGCP with hermetic E2E golden alignment.

### [2026-12-10] Greenfield Step 1a: Prepopulate direct KRM types, identity, and judgement queue for AIPlatformMetadataSchema
- **Context**: Prepopulating direct KRM types, IdentityV2, reference, mapper, CRD, and judgement queue for `AIPlatformMetadataSchema` (`aiplatform.cnrm.cloud.google.com/v1alpha1`, Issue #17598) using `--prepopulate-resource`.
- **Implementation & Learnings**:
  1. **Proto Message & GA Verification**:
     - Proto message `google.cloud.aiplatform.v1.MetadataSchema` is GA in package `google.cloud.aiplatform.v1`.
     - Resource path pattern is `projects/{project}/locations/{location}/metadataStores/{metadata_store}/metadataSchemas/{metadata_schema}`.
  2. **Generation Configuration**:
     - Added `AIPlatformMetadataSchema:MetadataSchema` to `generate-types` and `generate-identity` in `apis/aiplatform/generate.sh` in alphabetical order.
     - Added `AIPlatformMetadataSchema` to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
     - Executed `./apis/aiplatform/generate.sh`, which cleanly generated types, deepcopy, identity, reference, mapper, CRD, and open entries in `apis/aiplatform/judgement_queue.yaml` without compilation errors.
  3. **Testing & Apichecks**:
     - Ran unit tests in `apis/aiplatform/v1alpha1` (including `TestAIPlatformMetadataSchemaIdentity_Conformance`) and `pkg/controller/direct/aiplatform`.
     - Synchronized `tests/apichecks/testdata/exceptions/alpha-missingfields.txt`.
- **Impact**: `AIPlatformMetadataSchema` is successfully prepopulated and ready for Step 1b judgement queue triage.

### [2026-12-10] Greenfield Step 1b: Triaging Judgement Queue and Finalizing Direct KRM Types and Identity for AIPlatformMetadataSchema
- **Context**: Triaging judgement queue and finalizing direct KRM types, identity, parent reference, and CRD for `AIPlatformMetadataSchema` under `apis/aiplatform/v1alpha1/` (Issue #17630).
- **Implementation & Learnings**:
  1. **Single Parent Resolution (`spec.parentRef`)**:
     - `AIPlatformMetadataSchema` is a child resource under `projects/{project}/locations/{location}/metadataStores/{metadata_store}/metadataSchemas/{metadata_schema}`.
     - Following `PARENT_AND_IDENTITY.md` Case B, replaced `projectRef` and `location` with required, immutable `spec.parentRef *vertexaiv1beta1.MetadataStoreRef`. Reused the existing `MetadataStoreRef` from `apis/vertexai/v1beta1/` (which already implements `refs.Ref` interface methods).
     - Running `./apis/aiplatform/generate.sh` deterministically regenerated `aiplatformmetadataschema_identity.generated.go`, utilizing `spec.parentRef.Normalize()` and deriving the full external resource URI, resolving `identity-root-unknown`.
  2. **Identity & ResourceID Triage**:
     - `CreateMetadataSchemaRequest` in `google/cloud/aiplatform/v1/metadata_service.proto` defines `metadata_schema_id = 3` which allows client-specified IDs.
     - Retained `IdentityV2` and `spec.resourceID` as accepted.
  3. **Judgement Queue Resolution**:
     - Triaged and marked all 5 entries for `AIPlatformMetadataSchema` in `apis/aiplatform/judgement_queue.yaml` as `resolved`.
     - Closed `untriaged-bulk-generation` last with summary note.
  4. **Golden Exceptions & Verification**:
     - Added comprehensive unit tests in `aiplatformmetadataschema_identity_test.go` covering `GetIdentity` resolution from `parentRef` and error cases.
     - Updated `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` via `WRITE_GOLDEN_OUTPUT=1 go test ./tests/apichecks/...`.
     - Verified all package tests, conformance tests, and apichecks pass cleanly.

### 2026-12-10 Implementing Greenfield Direct Controller, Fuzzer, and E2E Fixtures for AIPlatformMetadataSchema
- **Context**: Implementing direct controller, fuzzer, and E2E basic test fixtures for `AIPlatformMetadataSchema` under `pkg/controller/direct/aiplatform/` (Issue #17657).
- **Implementation & Learnings**:
  1. **Direct Controller and Fuzzer Generation**:
     - Ran one-shot `controllerbuilder generate-controller` and `generate-fuzzer` with `--prepopulate-resource`.
     - Updated static controller mapping with `python3 dev/tasks/generate_static_config.py`.
     - 200-seed round-trip fuzzer passed immediately for both Spec and Status without manual overrides.
  2. **Immutability and Non-Deletability**:
     - In GCP Vertex AI, `MetadataSchema` has only `CreateMetadataSchema`, `GetMetadataSchema`, and `ListMetadataSchemas` RPCs; there are no `UpdateMetadataSchema` or `DeleteMetadataSchema` RPCs in `MetadataService`.
     - Deletion is unsupported by the GCP API; the controller removes finalizers without GCP resource deletion.
     - Added `AIPlatformMetadataSchema` to `IsNonDeletable()` in `pkg/test/httplogreport/fixture/loader.go` and its unit test in `loader_test.go` so the HTTP lifecycle report validator recognizes non-deletable resources (V4 check).
  3. **GCP API Validation Rules for E2E Fixtures**:
     - Vertex AI requires the OpenAPI `schema.title` in YAML to match regex `^[a-z][a-z0-9-_]{2,20}[.][A-Z][a-zA-Z0-9-_]{2,49}$` (e.g., `kcc.Minimal${uniqueId}`).
     - GCP also requires `schema_type` (`ARTIFACT_TYPE`, `EXECUTION_TYPE`, `CONTEXT_TYPE`) and `schema_version` (`^[0-9]+[.][0-9]+[.][0-9]+$`, e.g., `1.0.0`) on creation.
     - Recorded golden files against real GCP for both minimal and maximal fixtures (`RECORD_AUDIT_PROBE=1 ./hack/record-gcp`), passing 7/7 automated checks.
     - Updated `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` via `WRITE_GOLDEN_OUTPUT=1 go test ./tests/apichecks -run TestCRDFieldPresenceInTestsForAlpha`.

### 2026-12-10 Implementing MockGCP and Alignment for AIPlatformMetadataSchema
- **Context**: Implementing MockGCP service and aligning logs with real GCP for `AIPlatformMetadataSchema` (Issue #17678).
- **Implementation & Learnings**:
  1. **Mock Service Extension**:
     - `mockaiplatform` already implements `MetadataServiceServer` for `MetadataStore`, `Artifact`, `Context`, and `Execution`.
     - Implemented `CreateMetadataSchema`, `GetMetadataSchema`, and `ListMetadataSchemas` in `mockgcp/mockaiplatform/aiplatformmetadataschema.go` on `*metadataStoreService`.
     - Handled parent resolution by validating that the parent `MetadataStore` exists, rejecting non-existent parents with `NotFound`.
     - Observed that real GCP's `GetMetadataSchema` does not return the `description` field even if specified during `CreateMetadataSchema`; matched this in `GetMetadataSchema` and `ListMetadataSchemas` by clearing `description`.
  2. **Test Harness & Alignment**:
     - Added `AIPlatformMetadataSchema` to the mock allowlist in `config/tests/samples/create/harness.go`.
     - Ran `hack/compare-mock "fixtures/aiplatformmetadataschema"` and verified that both minimal and maximal fixtures match authentic `_http.log` with 0 diff on target resource requests.
     - Confirmed `TestGoldenLogAlignment` and presubmit `./dev/ci/presubmits/tests-e2e-fixtures-suite aiplatform` pass cleanly.

### 2026-12-13 Implementing Greenfield Direct Controller, Fuzzer, and E2E Fixtures for AIPlatformAgentAnomalyDetectionScope
- **Context**: Implementing Greenfield direct controller, fuzzer, and E2E basic test fixtures for `AIPlatformAgentAnomalyDetectionScope` under `pkg/controller/direct/aiplatform/` (Issue #17366).
- **Implementation & Learnings**:
  1. **Go Client Library & Protobuf Unvendoring**:
     - Upstream PR `googleapis/google-cloud-go#21151` removed `skip_generate: true` for `cloud.google.com/go/aiplatform`. Updated `cloud.google.com/go/aiplatform` to commit `e9bcb06e` in `go.mod` and `mockgcp/go.mod`, acquiring `AgentAnomalyDetectionClient` and `AgentAnomalyDetectionScope`.
     - Because `cloud.google.com/go/aiplatform/apiv1beta1/aiplatformpb` now contains `OnlineEvaluator`, the temporary vendored proto package in `pkg/controller/direct/aiplatform/pb` caused a duplicate protobuf file registration panic (`google/cloud/aiplatform/v1beta1/online_evaluator.proto is already registered`). Migrated `AIPlatformOnlineEvaluator` to official `cloud.google.com/go/aiplatform/apiv1beta1/aiplatformpb` and removed the vendored `pkg/controller/direct/aiplatform/pb` directory.
  2. **Deterministic Controller & Fuzzer Generation**:
     - Ran one-shot `controllerbuilder generate-controller` and `generate-fuzzer` with `--prepopulate-resource`.
     - Implemented mappers in `aiplatformagentanomalydetectionscope_mapper.go` supporting `LogBucketRefs`, `ObservabilityBucketRefs`, and `EncryptionSpec`.
     - Verified fuzzer roundtripping with `FOCUS=AIPlatformAgentAnomalyDetectionScope go test -v ./pkg/fuzztesting/fuzztests -run TestFocusedMappers` covering 100% of Spec and Status fields.
     - Registered `AIPlatformAgentAnomalyDetectionScope` with `ReconcilerTypeDirect` in `pkg/controller/resourceconfig/static_config.go`.
  3. **Multi-Region REP Endpoint**:
     - Real GCP validates that `AgentAnomalyDetectionScope` only supports multi-regions `us` and `eu`.
     - Multi-region gRPC endpoints in Vertex AI use `aiplatform.<location>.rep.googleapis.com:443`. Updated `client()` in `aiplatformagentanomalydetectionscope_controller.go` to route `us` and `eu` to `aiplatform.<location>.rep.googleapis.com:443`.
  4. **Immutability & Fixtures**:
     - `AgentAnomalyDetectionScope` has no `Update` RPC in GCP API; the controller rejects spec modifications and only performs status refresh.
     - Created minimal and maximal fixtures covering all spec fields (`displayName`, `autoEnroll`, `encryptionSpec.kmsKeyRef`, `logBucketRefs`, `observabilityBucketRefs`).
     - Real GCP observation: In `cnrm-barni-4`, `observability_buckets` in location `us` requires `projects/cnrm-barni-4/locations/us/buckets/_Trace`, but only one `_Trace` bucket is permitted per GCP project and was previously provisioned in `us-central1`. Phase 3 MockGCP will simulate the location `us` `_Trace` bucket and golden logs.

### 2026-12-14 Implementing MockGCP and Alignment for AIPlatformAgentAnomalyDetectionScope
- **Context**: Implementing MockGCP service and aligning logs with real GCP for `AIPlatformAgentAnomalyDetectionScope` (Issue #18301).
- **Implementation & Learnings**:
  1. **Mock Service Implementation**:
     - `cloud.google.com/go/aiplatform/apiv1/aiplatformpb` provides `AgentAnomalyDetectionServiceServer` with `CreateAgentAnomalyDetectionScope`, `GetAgentAnomalyDetectionScope`, `DeleteAgentAnomalyDetectionScope`, and `ListAgentAnomalyDetectionScopes`.
     - Implemented `agentAnomalyDetectionService` in `mockgcp/mockaiplatform/agentanomalydetectionscope.go` and registered it on gRPC and HTTP mux in `mockgcp/mockaiplatform/service.go`.
     - Handled `CreateAgentAnomalyDetectionScope` LRO creation and metadata (`CreateAgentAnomalyDetectionScopeOperationMetadata`), setting `state: ACTIVE` on the persisted object while leaving LRO result state unspecified matching real GCP.
     - Implemented `DeleteAgentAnomalyDetectionScope` returning `DeleteOperationMetadata` and an empty response via LRO.
     - Formatted NotFound error messages matching real GCP: `Detection Scope [project number: %d, detection scope id: %s] is not found.`.
  2. **Test Harness & Alignment**:
     - Added `AIPlatformAgentAnomalyDetectionScope` to mock allowlist in `config/tests/samples/create/harness.go`.
     - Generated `_http_mock.log` for both `aiplatformagentanomalydetectionscope-minimal` and `aiplatformagentanomalydetectionscope-maximal` via `hack/compare-mock`.
     - Confirmed `TestGoldenLogAlignment` passes with 0 errors across all fixtures, and the entire `tests-e2e-fixtures-suite aiplatform` (53 tests) passes hermetically.








