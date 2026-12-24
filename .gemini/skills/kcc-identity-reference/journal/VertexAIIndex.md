When implementing VertexAIIndex, I found:
1. `VertexAIIndex` uses server-generated IDs (`identity.ServerGeneratedIdentity`). In GCP Vertex AI, Index IDs are numeric and assigned by the service on creation. In KCC, `spec.resourceID` is optional and used for acquisition only.
2. `VertexAIIndexIdentity` and `VertexAIIndexRef` previously existed in `apis/vertexai/v1beta1/` with a partial implementation for external references, but `VertexAIIndex` did not implement `identity.Resource`, nor was it registered with `refs.Register(&VertexAIIndexRef{}, &VertexAIIndex{})`.
3. Adding `${CONTROLLERBUILDER} generate-identity` in `apis/vertexai/generate.sh` deterministically generated `vertexaiindex_identity.generated.go` containing `HasIdentitySpecified()`, `getIdentityFromVertexAIIndexSpec()`, `GetIdentity()`, and `_ identity.Resource = &VertexAIIndex{}`.
4. Resolved the `identity-server-generated-id` entry in `apis/vertexai/judgement_queue.yaml`.
5. Updated `vertexaiindex_reference.go` to register `&VertexAIIndex{}` with `refs.Register` and updated `Normalize` fallback to inspect `status.name`, `status.observedState.name`, and ready condition before falling back to spec.
