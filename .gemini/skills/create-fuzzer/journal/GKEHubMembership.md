# Journal: GKEHubMembership Fuzzer Implementation

## Observations & Learnings

### 1. Fuzzing GKEHubMembership with NoProto/OpenAPI Mappers
- `GKEHubMembership` is managed via the Google Cloud GKE Hub REST/OpenAPI client (`google.golang.org/api/gkehub/v1.Membership`), consistent with other GKE Hub resources like `GKEHubFleet`, `GKEHubMembershipBinding`, `GKEHubNamespace`, and `GKEHubScopeRBACRoleBinding`.
- Registered using `fuzztesting.RegisterKRMFuzzer_NoProto`.
- Direct controller package `pkg/controller/direct/gkehub` was already registered in `pkg/controller/direct/register/register.go`.

### 2. Field Mapping & Classification
- **Spec Fields**:
  - `Authority.Issuer`: Maps to `.Authority.Issuer`.
  - `Description`: Maps to `.Description`.
  - `Endpoint.GkeCluster.ResourceRef`: Maps to `.Endpoint.GkeCluster.ResourceLink`.
  - `Endpoint.KubernetesResource.MembershipCrManifest`: Maps to `.Endpoint.KubernetesResource.MembershipCrManifest`.
  - `Endpoint.KubernetesResource.ResourceOptions.ConnectVersion`: Maps to `.Endpoint.KubernetesResource.ResourceOptions.ConnectVersion`.
  - `Endpoint.KubernetesResource.ResourceOptions.V1beta1Crd`: Maps to `.Endpoint.KubernetesResource.ResourceOptions.V1beta1Crd`.
  - `ExternalId`: Maps to `.ExternalId`.
  - Note: Parent sub-structs containing spec fields (`.Endpoint.GkeCluster`, `.Endpoint.KubernetesResource.ResourceOptions`) are registered as SpecFields so that opposite status fuzzer does not fuzz empty instances.
  - `InfrastructureType`: Deprecated legacy field in DCL, not present in GA `gkehub/v1` API.
  - `Location`, `ResourceID`: Identity fields.
- **Status Fields**:
  - `Authority.IdentityProvider`: Maps to `.Authority.IdentityProvider`.
  - `Authority.WorkloadIdentityPool`: Maps to `.Authority.WorkloadIdentityPool`.
  - `CreateTime`: Maps to `.CreateTime`.
  - `DeleteTime`: Maps to `.DeleteTime`.
  - `Endpoint.KubernetesMetadata`: Maps to `.Endpoint.KubernetesMetadata` and its child fields (`KubernetesApiServerVersion`, `MemoryMb`, `NodeCount`, `NodeProviderId`, `UpdateTime`, `VcpuCount`).
  - `Endpoint.KubernetesResource.ConnectResources`: Maps to `.Endpoint.KubernetesResource.ConnectResources[].{ClusterScoped, Manifest}`.
  - `Endpoint.KubernetesResource.MembershipResources`: Maps to `.Endpoint.KubernetesResource.MembershipResources[].{ClusterScoped, Manifest}`.
  - `LastConnectionTime`: Maps to `.LastConnectionTime`.
  - `State`: Maps to `.State` and `.State.Code`.
  - `UniqueId`: Maps to `.UniqueId`.
  - `UpdateTime`: Maps to `.UpdateTime`.
- **Identity & Untriaged Fields**:
  - `.Name`: GCP resource name (`f.IdentityField(".Name")`).
  - `.ClusterTier`, `.MembershipType`, `.MonitoringConfig`, `.Labels`, `.Authority.OidcJwks`, `.Authority.ScopeTenancy*`, `.Endpoint.ApplianceCluster`, `.Endpoint.EdgeCluster`, `.Endpoint.GkeCluster.ClusterMissing`, `.Endpoint.GoogleManaged`, `.Endpoint.MultiCloudCluster`, `.Endpoint.OnPremCluster`, `.Endpoint.KubernetesResource.ResourceOptions.K8s*`: marked with `f.Unimplemented_NotYetTriaged`.
- **JSON Bookkeeping**:
  - `.ForceSendFields`, `.NullFields`, `.ServerResponse` ignored via `f.Ignore_JSONBookkeeping`.

### 3. Verification
- Verified round-trip correctness via `FOCUS=GKEHubMembership go test -count=1 -v ./pkg/fuzztesting/fuzztests/ -run TestFocusedMappers`.
- Verified service attribution via `go test -count=1 -v ./pkg/fuzztesting/fuzztests/ -run TestFuzzersAttributedToService`.
- Confirmed `GKEHubMembership` is recognized as covered in `TestListTypesWithoutFuzzers`.
