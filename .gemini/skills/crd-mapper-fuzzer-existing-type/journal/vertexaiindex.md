# VertexAIIndex Journal

## Context
Implementing direct KRM types and updating `generate.sh` for VertexAIIndex in `apis/vertexai/v1beta1/`.

## Challenges & Solutions

### 1. Schema Compatibility and Top-level Struct Descriptions
- **Problem**: Adding doc comments to `VertexAIIndexSpec` and `VertexAIIndexStatus` generated OpenAPI descriptions for `spec` and `status`, which caused `_no_description.spec=true` and `_no_description.status=true` diffs in `dev/tasks/diff-crds`.
- **Solution**: Removed doc comments on `type VertexAIIndexSpec struct` and `type VertexAIIndexStatus struct` to preserve the absence of descriptions on `spec` and `status` in the baseline CRD.

### 2. Matching Engine Metadata Mapping
- **Problem**: In proto `google.cloud.aiplatform.v1beta1.Index`, `metadata` is a `google.protobuf.Value`, while in the KCC CRD schema, `metadata` is a structured object (`IndexMetadata`) with nested structs `config` (`IndexConfig`) and `contentsDeltaUri`. The generated mapper called `IndexMetadata_v1beta1_FromProto` and `IndexMetadata_v1beta1_ToProto`, which were undefined.
- **Solution**: Hand-coded `IndexMetadata_v1beta1_FromProto` and `IndexMetadata_v1beta1_ToProto` in `pkg/controller/direct/vertexai/mappers.go` using `json.Marshal` / `protojson.Unmarshal` via `JSON_v1alpha1_FromProto` and `structpb.Value`. Also added `VertexAIIndexSpec_DisplayName_ToProto` to map the required string `displayName`.

### 3. Preserving Unknown Fields for BruteForceConfig
- **Problem**: In the baseline CRD, `spec.metadata.config.algorithmConfig.bruteForceConfig` is an empty object with `x-kubernetes-preserve-unknown-fields: true`. Using `// +kubebuilder:validation:Schemaless` removed `type: object`, causing schema mismatch (`json` vs `empty-object`).
- **Solution**: Annotated `IndexBruteForceConfig` with `// +kubebuilder:pruning:PreserveUnknownFields` (without `Schemaless`) to ensure `type: object` with `x-kubernetes-preserve-unknown-fields: true` is generated. Allowed widening of `empty-object` to `json` in `TestCRDBackwardCompatibility` and removed `vertexaiindexes` from `knownInvalidCRDs`.
