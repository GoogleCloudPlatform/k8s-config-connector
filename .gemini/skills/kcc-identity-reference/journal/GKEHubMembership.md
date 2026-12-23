# Journal: GKEHubMembership Identity and Reference Implementation

## Summary
Updated `GKEHubMembership` identity and reference implementation to comply with `identity.IdentityV2` and `refs.Ref` standards.

## Details
1. **Identity (`apis/gkehub/v1beta1/gkehubmembership_identity.go`)**:
   - Implemented `identity.IdentityV2` on `*GKEHubMembershipIdentity` and `identity.Resource` on `*GKEHubMembership`.
   - Pattern: `"projects/{projectID}/locations/{location}/memberships/{membershipID}"`.
   - Host: `"gkehub.googleapis.com"`.
   - Implemented `ParentString()` returning `"projects/{project}/locations/{location}"`.
   - Implemented `getIdentityFromGKEHubMembershipSpec`: extracts `resourceID` via `refs.GetResourceID`, `projectID` via `refs.ResolveProjectID`, and location from `spec.location`.
   - Implemented `GetIdentity`: calls `getIdentityFromGKEHubMembershipSpec` and cross-checks against `status.externalRef` when present to ensure drift detection and identity stability.
   - Preserved legacy methods (`ID()`, `Parent()`, `NewGKEHubMembershipIdentity()`, etc.) for backwards compatibility.

2. **Reference (`apis/gkehub/v1beta1/gkehubmembership_reference.go`)**:
   - Registered reference with `refsv1beta1.Register(&GKEHubMembershipRef{}, &GKEHubMembership{})`.
   - Implemented `ParseExternalToIdentity()`.
   - Structured `Normalize` with typed fallback `getIdentityFromGKEHubMembershipSpec`.

3. **Tests & Verification**:
   - Added unit tests in `apis/gkehub/v1beta1/gkehubmembership_identity_test.go` covering relative names, regional names, domain URIs, HTTPS URLs, and `GetIdentity` behaviors (normal, custom resourceID, matching status externalRef, mismatch error).
   - Ran `WRITE_GOLDEN_OUTPUT=1 go test -v -run TestGoldenIdentitiesYamlFiles ./pkg/cli/powertools/cais/...` to update `_identities.yaml` golden outputs for fixtures depending on `GKEHubMembership`.
