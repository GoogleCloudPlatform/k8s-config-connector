# CloudSecurityCompliance Journal

### [2026-06-03] Initial Scaffold of CloudSecurityComplianceCloudControl
- **Context**: Implementing the Phase 1 skeleton (types, CRD, and IdentityV2) for `CloudSecurityComplianceCloudControl` under the API group `cloudsecuritycompliance.cnrm.cloud.google.com/v1alpha1`.
- **Problem**: The pinned Google APIs SHA (`731d7f2ab6`) in `apis/git.versions` did not contain the proto files for `cloudsecuritycompliance.v1`, which was only introduced on June 2, 2026.
- **Solution**: Updated `apis/git.versions` to point to the latest Google APIs master SHA (`5481332007e57ad3d9cb81e83ff6bf9c449476b6`) to successfully compile and scaffold the direct types using `controllerbuilder`.
- **Impact**: Any subsequent phases (Phase 2 controller implementation, Phase 3 mock alignment) must use the updated Google APIs SHA to build properly.

### [2026-06-05] Initial Scaffold of CloudSecurityComplianceFramework
- **Context**: Implementing the Phase 1 skeleton (types, CRD, and IdentityV2) for `CloudSecurityComplianceFramework` under the API group `cloudsecuritycompliance.cnrm.cloud.google.com/v1alpha1` (Issue #9256).
- **Problem**: Running `generate.sh` resulted in commented-out unreachable types (such as `Framework` and `FrameworkObservedState`) in `types.generated.go` because the types weren't initially referenced in `framework_types.go`. Additionally, naming package-level helper functions like `resolveOrganizationID` caused redclaration namespace collisions with `cloudsecuritycompliancecloudcontrol_identity.go`.
- **Solution**: 
  1. Defined `CloudSecurityComplianceFrameworkSpec` and `CloudSecurityComplianceFrameworkObservedState` in `framework_types.go` pointing to the proto definitions, then ran the type generator again to uncomment and generate deepcopy methods.
  2. Renamed the helper function `resolveOrganizationID` in `cloudsecuritycomplianceframework_identity.go` to the uniquely-named `resolveFrameworkOrganizationID`.
- **Impact**: Code compiles and formats flawlessly, and all tests pass.

### [2026-12-16] Judgement Queue Triage for CloudSecurityComplianceFrameworkDeployment
- **Context**: Triaging `judgement_queue.yaml` and finalizing direct KRM types, identity, references, controller, and fuzzer for `CloudSecurityComplianceFrameworkDeployment` (Issue #18572).
- **Decisions**:
  1. `FrameworkReference`: Modeled `spec.framework.framework` as `FrameworkRef *CloudSecurityComplianceFrameworkRef`. To prevent `*Ref` from appearing in status (`CloudControlDeployment.frameworkDeploymentReferences`), also defined `FrameworkDeploymentReferenceObservedState` using `FrameworkReferenceObservedState` with string framework name.
  2. `Etag`: Removed `etag` from spec and moved to `ObservedState`, updating `manual_mappers.go`.
  3. `TargetResourceConfig`: `existingTargetResource`, `folderCreationConfig.parent`, and `projectCreationConfig.parent` are polymorphic resource names (organizations, folders, projects, applications) that cannot be modeled as a single typed KCC reference, so deferred in `refs_deferred.txt` (and `deferred` in `judgement_queue.yaml`). `projectCreationConfig.billingAccountID` is modeled as `billingAccountRef` (`*billingv1alpha1.BillingAccountRef`), with `TargetResourceCreationConfigObservedState` defined to keep status reference-free.
  4. `*WithRequired` Types: Enforced proto-required fields for `CloudSecurityComplianceFrameworkDeployment` via scoped `CloudControlDetailsWithRequired`, `ParameterWithRequired`, `ParamValueWithRequired`, and `StringListWithRequired`.
  5. `generate-identity`: Added `--pattern CloudSecurityComplianceFrameworkDeployment=organizations/{organization}/locations/{location}/frameworkDeployments/{frameworkDeployment}` to lock in the pattern. Added the URL format to exceptions in `pkg/gcpurls/registry_test.go`.
- **Impact**: All apichecks, unit tests, fuzzer roundtrips, and CRD backward compatibility tests pass cleanly.

### [2026-12-16] Controller and E2E Fixtures for CloudSecurityComplianceFrameworkDeployment
- **Context**: Implementing direct controller, E2E fixtures, and fuzzer for `CloudSecurityComplianceFrameworkDeployment` (Issue #18694).
- **Findings & Decisions**:
  1. Immutable Resource: `DeploymentClient` provides no `UpdateFrameworkDeployment` RPC in the GCP API; updates are unsupported and `update.yaml` is omitted per the skill instructions.
  2. Adapter Reference Normalization: Ensured `common.NormalizeGreenfieldReferences` runs first in `AdapterForObject`.
  3. Dependencies & Target Resource: Fixtures require `CloudSecurityComplianceCloudControl` and `CloudSecurityComplianceFramework` as dependencies. In test fixtures, `targetResourceConfig.existingTargetResource` deploys to `projects/${projectId}` with enforcement mode `DETECTIVE`.
  4. Real GCP Unvendored Fields: Real GCP API responses for `FrameworkDeployment` return `productTypes` inside `ccDeployments[].parameterSubstitutedCloudControl`, which is absent in the vendored googleapis protobuf definitions in `.build/googleapis.pb`. Added `google.cloud.cloudsecuritycompliance.v1.FrameworkDeployment` and `CloudControl` to the `discardUnknown` exception list in `pkg/test/httplogreport/validator/protovalidate.go`.
- **Impact**: Both minimal and maximal E2E fixtures recorded authentic real GCP HTTP logs (`_http.log`) and audit probe markers (`_audit_probe.log`), passing all 7/7 automated HTTP lifecycle validation checks.

