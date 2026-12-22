# Journal: NetworkServicesEndpointPolicy Direct Types & generate.sh (Step 1)

## Learnings & Observations

1. **`_no_description` on Reference Fields in Baseline CRD**:
   - In the baseline CRD, reference properties like `authorizationPolicyRef`, `clientTlsPolicyRef`, and `serverTlsPolicyRef` did not have a `description` field at the property level (only their child properties such as `external` had descriptions).
   - If importing reference types with doc comments on the type definition (e.g., `type AuthorizationPolicyRef struct`), `controller-gen` attaches that doc comment to the property description in OpenAPI, triggering `_no_description.<field>=true` schema diffs.
   - Defining local reference types (`EndpointpolicyAuthorizationPolicyRef`, etc.) without a top-level doc comment ensures `controller-gen` emits no description on the property, matching the baseline CRD exactly.

2. **Integer Format Preservation**:
   - The baseline CRD specified `status.observedGeneration` as `type: integer` without format.
   - Using Go `*int` rather than `*int64` ensures `controller-gen` produces `type: integer` without `format: int64`.

3. **Controller-gen Import Disambiguation**:
   - In packages like `networkservices` that import both `apis/compute/refs` and `apis/refs`, `controller-gen` can get confused about import aliases if both packages end in `refs`.
   - Defining custom local reference structs (`EndpointpolicyProjectRef`, etc.) for references matching the legacy shape avoided alias collision and prevented duplicate import errors in `zz_generated.deepcopy.go`.

4. **Handcoded Mappers for Required Scalars and Enums**:
   - KRM spec fields like `type` are required scalar primitives (`string`), while the proto uses an enum `EndpointPolicyType`.
   - Providing handcoded `NetworkServicesEndpointPolicySpec_v1beta1_FromProto` and `ToProto` (and `EndpointpolicyMetadataLabels_v1beta1_FromProto` / `ToProto`) in `mappers.go` cleanly resolves enum conversion and non-pointer scalar string mapping.
