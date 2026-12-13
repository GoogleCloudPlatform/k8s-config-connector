# IAM Journal

## Prepopulate Notes
- `IAMPolicyBinding`: `v1beta1/iamdenypolicy_types.go` already defines a non-resource helper struct `IAMPolicyBinding`. When adding the new v1alpha1 `IAMPolicyBinding` CRD type, `controller-gen` matches the struct name in `v1beta1` and attempts to register `v1beta1` as a CRD version, failing with `CRD for IAMPolicyBinding.iam.cnrm.cloud.google.com has no storage version`. Adding `// +kubebuilder:skipversion` to the `IAMPolicyBinding` struct in `apis/iam/v1beta1/iamdenypolicy_types.go` instructs `controller-gen` to omit `v1beta1` from the generated CRD spec, resolving the collision cleanly.

## Judgement Notes
- `IAMPolicyBinding`: Multi-parent resource supporting project, folder, and organization scopes (`projects/{project}/locations/{location}/policyBindings/{policyBinding}`, `folders/{folder}/locations/{location}/policyBindings/{policyBinding}`, `organizations/{organization}/locations/{location}/policyBindings/{policyBinding}`). `ProjectRef`, `FolderRef`, and `OrganizationRef` are modelled on `IAMPolicyBindingSpec`.
- `IAMAccessPolicy`: Multi-parent resource supporting project, folder, and organization scopes (`projects/{project}/locations/{location}/accessPolicies/{accessPolicy}`, `folders/{folder}/locations/{location}/accessPolicies/{accessPolicy}`, `organizations/{organization}/locations/{location}/accessPolicies/{accessPolicy}`). `ProjectRef`, `FolderRef`, and `OrganizationRef` are modelled on `IAMAccessPolicySpec` with CEL validation ensuring at most one is specified. `etag` is moved from spec to status.observedState. Resource documentation link updated to REST reference URL.

## Direct Controller Notes
- `IAMPolicyBinding`: Generated direct controller (`iampolicybinding_controller.go`), fuzzer (`iampolicybinding_fuzzer.generated.go`), and mappers (`iampolicybinding_mapper.go`) via `controllerbuilder generate-controller` and `generate-fuzzer --prepopulate-resource`. The fuzzer passes 200/200 seeds without errors.

## MockGCP Notes
- `IAMPolicyBinding`: Implemented MockGCP support for `PolicyBindings` and `PrincipalAccessBoundaryPolicies` (`google.iam.v3`) under `mockgcp/mockiam/`, as well as `workloadIdentityPools` support (`google.iam.v1`). Generated grpc-gateway bindings for `google.iam.v3` protobuf services. Aligned mock behavior with real GCP golden logs using `StartLRO` for asynchronous operations.
