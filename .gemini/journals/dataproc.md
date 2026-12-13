### [2026-05-26] DataprocSession Scaffolding Unreachable Types
- **Context**: Scaffolding direct types for DataprocSession (KCC issue 8682).
- **Problem**: Inner types from the proto like `JupyterConfig`, `SparkConnectConfig`, and `SessionStateHistory` were pruned by `generate-crds` because the initial generated `DataprocSessionSpec` did not embed them. Also, the Greenfield reviewer requires scalar primitives to be pointers, but `generate-types` generated `Location string`.
- **Solution**: Manually copied the definitions for the unreachable types from `types.generated.go` into `session_types.go` and updated `DataprocSessionSpec` and `DataprocSessionObservedState` to reference them. Changed `Location string` to `Location *string` to satisfy the review invariant.
- **Impact**: Agents must check for pruned/unreachable types in `types.generated.go` and manually include them in the `_types.go` file if they correspond to proto fields that are intended to be exposed. Additionally, verify primitive types like `Location` are pointers.

### [2026-06-05] DataprocSessionTemplate Scaffolding and SparkConnectConfig Resolution
- **Context**: Implementing direct types for `DataprocSessionTemplate` under `apis/dataproc/v1alpha1`.
- **Problem**: The GCP API proto defines `SparkConnectConfig` as an empty message `message SparkConnectConfig {}`. The generator identifies this and, because of an annotation in `session_types.go`, believes the type is non-generated but it was actually never defined. Using `SparkConnectConfig` in the new `DataprocSessionTemplateSpec` would lead to compilation errors.
- **Solution**: Explicitly defined `SparkConnectConfig` as `type SparkConnectConfig struct {}` with the `// +kcc:proto=google.cloud.dataproc.v1.SparkConnectConfig` annotation inside `sessiontemplate_types.go`. This satisfies the generator while providing the correct type definition for compilation.
- **Impact**: When implementing Dataproc resources that utilize `SparkConnectConfig`, the struct is now fully defined and compiled.

### [2026-07-03] DataprocSession Direct Controller Deletion LRO and Mock Alignment
- **Context**: Greenfield implementation of DataprocSession direct controller, fuzzer, and mockgcp support.
- **Problem**: The Dataproc SDK/API specifies that deleting a session returns `dataprocpb.Session` as the LRO result rather than `google.protobuf.Empty`. A mock implementation that returns `Empty` will cause the client library's `Wait(ctx)` method to panic or fail with a type mismatch error: `mismatched message type: got "google.protobuf.Empty", want "google.cloud.dataproc.v1.Session"`.
- **Solution**: Aligned MockGCP to return the deleted `Session` message in the `DeleteSession` LRO instead of an empty message.
- **Impact**: Any direct controller waiting on Dataproc job or session deletion operations should expect the LRO to yield a fully-populated `Session` object. Ensure MockGCP registers and returns the actual deleted resource.

### [2026-12-13] DataprocNodeGroup Scaffolding and Non-Declarative Flag
- **Context**: Prepopulating direct KRM types, identity, and judgement queue for DataprocNodeGroup.
- **Problem**: `controllerbuilder generate-types` flagged `DataprocNodeGroup` (`google.cloud.dataproc.v1.NodeGroup`) as non-declarative because the API defines `CreateNodeGroup` without `UpdateNodeGroup`.
- **Solution**: Passed `--allow-non-declarative` to `generate-types` in `apis/dataproc/generate.sh`. The proto resource pattern is `projects/{project}/regions/{region}/clusters/{cluster}/nodeGroups/{node_group}`, which makes it a child of a Dataproc cluster.
- **Impact**: Future steps will handle parent cluster resolution during judgement queue triage (Step 1b).

### [2026-12-13] DataprocNodeGroup Judgement Queue Triage and Parent Cluster Reference
- **Context**: Triaging judgement queue and finalizing KRM types and identity for DataprocNodeGroup (Issue 18184).
- **Problem**: DataprocNodeGroup is a child resource under `projects/{project}/regions/{region}/clusters/{cluster}/nodeGroups/{node_group}`. Initial scaffolding had `projectRef` and `location` in `Spec`, leaving parent reference and identity resolution open.
- **Solution**: Replaced `projectRef` and `location` with a single immutable `parentRef *dataprocv1beta1.DataprocClusterRef`. Preserved `labels map[string]string` in `Spec` per greenfield direct resource review requirements. Resolved all 4 judgement queue entries in `apis/dataproc/judgement_queue.yaml`.
- **Impact**: `controllerbuilder generate-identity` parses identity from `spec.parentRef.Normalize(...)` plus `resourceID`. All apichecks, identity conformance, and mapper round-trip fuzz tests pass.



