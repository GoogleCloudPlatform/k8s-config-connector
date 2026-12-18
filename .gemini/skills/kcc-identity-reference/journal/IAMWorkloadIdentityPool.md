### [2026-12-18] IAMWorkloadIdentityPool Identity & Refs
- **Context**: Moving IAMWorkloadIdentityPool to `identity.IdentityV2` and `refs.Ref` pattern for issue #18934.
- **Problem**:
    1. IAMWorkloadIdentityPool lacked `_identity.go` and `_reference.go` implementations of `identity.IdentityV2` and `refs.Ref`.
    2. The proto definition marked `.name` as `OUTPUT_ONLY`, triggering an `identity-server-generated-id` judgement queue entry.
- **Solution**:
    1. Confirmed from DCL service code and GCP IAM REST API that WorkloadIdentityPool uses client-specified IDs passed via `workloadIdentityPoolId` query parameter on creation. Resolved the judgement queue entry with `resolution: accepted`.
    2. Added `controllerbuilder generate-identity` command for `IAMWorkloadIdentityPool:WorkloadIdentityPool` with service `google.iam.v1beta` to `apis/iam/generate.sh`.
    3. Generated canonical `iamworkloadidentitypool_identity.generated.go`, `iamworkloadidentitypool_reference.generated.go`, and conformance test `iamworkloadidentitypool_identity_generated_test.go`.
    4. Implemented unit tests in `apis/iam/v1beta1/iamworkloadidentitypool_identity_test.go` covering `FromExternal`, `GetIdentity` (including spec resolution, Status.ExternalRef matching, mismatch error, and invalid format error), and `IAMWorkloadIdentityPoolRef.Normalize`.
    5. Ran `WRITE_GOLDEN_OUTPUT=1 go test -v ./pkg/cli/powertools/cais/...` to update `_identities.yaml` fixtures for IAMWorkloadIdentityPool and dependent resources.
- **Impact**: IAMWorkloadIdentityPool adheres fully to the standard `IdentityV2` and `refs.Ref` pattern using `gcpurls.Template`.
