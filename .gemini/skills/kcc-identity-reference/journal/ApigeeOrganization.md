# ApigeeOrganization Identity and Reference Journal

## Observations & Learnings

- **MockGCP Protos & Hand-Written Identity/Ref**: Apigee APIs do not have standard `cloud.google.com/go/apigee/apiv1/apigeepb` protobuf packages in the Google Cloud Go SDK; instead MockGCP defines `mockgcp.cloud.apigee.v1`. Because `controllerbuilder generate-identity` rejects MockGCP protobuf packages, the identity, reference, and unit test files were hand-written following the canonical patterns.
- **Identity Pattern**:
  - The URL format for `ApigeeOrganization` is `organizations/{organization}` on `apigee.googleapis.com`.
  - The struct field is `Organization string`, matching the `{organization}` template token.
  - In GCP Apigee, an organization's ID is the GCP project ID. `getIdentityFromApigeeOrganizationSpec` first checks `spec.resourceID` (trimming any `"organizations/"` prefix) and otherwise resolves the project ID from `spec.projectRef` via `refs.ResolveProjectID`.
  - In `GetIdentity`, the spec identity is cross-checked against `status.externalRef` or `status.projectId` (used by DCL).
- **Reference Pattern & Fallback**:
  - `ApigeeOrganizationRef` implements `refs.Ref` and `refs.ExternalRef`, registered via `refs.Register`.
  - In `Normalize`, fallback for the legacy DCL controller checks `status.projectId`. If empty, it returns `""` which signals `k8s.NewReferenceNotReadyError`.
- **Dependent Identities**:
  - Dependent identities (`ApigeeAPIProduct` and `ApigeeNATAddress`) that referenced `ParentID.ResourceID` were updated to `ParentID.Organization`.
- **Golden Test Fixtures**:
  - Running `TestGoldenIdentitiesYamlFiles` updated the `_identities.yaml` files for `apigeeorganization` and `apigeeenvironment` test fixtures from `caisURL: unknown` to `caisURL: //apigee.googleapis.com/organizations/${TEST_DEPENDENT_ORG_PROJECT_ID}`.
