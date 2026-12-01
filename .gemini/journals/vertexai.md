### 2026-07-02 VertexAIDeploymentResourcePool Direct Controller Implementation
- **Context**: Greenfield implementation of VertexAIDeploymentResourcePool direct controller and its MockGCP service.
- **Problem**: Long-running operations for Create/Update and deletion generic metadata expectations had to be carefully aligned, and mock support had to be explicitly enabled in `config/tests/samples/create/harness.go` to prevent the E2E tests from skipping the GVK.
- **Solution**: Implemented the direct controller under `pkg/controller/direct/vertexai/deploymentresourcepool` using the `apiv1beta1` REST client. Registered the mock implementation for `DeploymentResourcePoolService` in MockGCP and updated `config/tests/samples/create/harness.go` to support the GVK.
- **Impact**: Enables end-to-end testing of `VertexAIDeploymentResourcePool` against both MockGCP and real GCP without hitting skips.

### 2026-12-01 VertexAIFeatureGroup Prepopulate
- **Context**: Greenfield Step 1a prepopulation of VertexAIFeatureGroup direct KRM types, identity, and judgement queue.
- **Details**: Prepopulated VertexAIFeatureGroup using `--service google.cloud.aiplatform.v1` for `vertexai.cnrm.cloud.google.com/v1alpha1` with `--prepopulate-resource`.
- **Identity & Reference**: Generated `vertexaifeaturegroup_identity.generated.go`, `vertexaifeaturegroup_reference.generated.go`, and conformance unit test `vertexaifeaturegroup_identity_generated_test.go`.
- **Judgement Queue**: Emitted `apis/vertexai/judgement_queue.yaml` with open `untriaged-bulk-generation` entry for Step 1b triage.

### 2026-12-01 VertexAIFeatureGroup Types Finalization
- **Context**: Greenfield Step 1b triage of judgement queue and finalization of direct KRM types, identity, and direct controller/fuzzer/mapper for `VertexAIFeatureGroup`.
- **Parent & Location**: Replaced `ProjectRef` and `Location` with inlined `*parent.ProjectAndLocationRef` in `VertexAIFeatureGroupSpec`.
- **Etag & Labels**: Moved `Etag` from Spec to `VertexAIFeatureGroupObservedState`. Retained `Labels map[string]string` in `VertexAIFeatureGroupSpec` (for greenfield direct resources and CRD backward compatibility), mapped in controller and fuzzer.
- **Judgement Queue**: Resolved all entries for `VertexAIFeatureGroup` in `apis/vertexai/judgement_queue.yaml`.
- **Controller/Mapper/Fuzzer**: Updated direct controller `Export()` method to set `ProjectAndLocationRef`, updated mapper to map `Etag` in `ObservedState`, and updated fuzzer fields.


