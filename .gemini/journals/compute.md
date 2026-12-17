# Compute Service Journals

### [2026-12-29] Greenfield Step 1b: Triage judgement queue and finalize direct KRM types and identity for ComputePublicDelegatedPrefix
- **Context**: Triaged and resolved all 16 entries in `apis/compute/judgement_queue.yaml` and finalized direct KRM types, identity, CRD schema, and mappers for `ComputePublicDelegatedPrefix` (`compute.cnrm.cloud.google.com/v1alpha1`, issue #20059) backing `google.cloud.compute.v1.PublicDelegatedPrefix` following Greenfield Step 1b (`judgement/SKILL.md`).
- **Hierarchy, Pattern & Identity**:
  - `PublicDelegatedPrefix` in Compute Engine API v1 (`compute.googleapis.com`) can be regional (`projects/{project}/regions/{region}/publicDelegatedPrefixes/{publicDelegatedPrefix}`) or global (`projects/{project}/global/publicDelegatedPrefixes/{publicDelegatedPrefix}`).
  - Retained required `spec.projectRef` (`*refsv1beta1.ProjectRef`, `// +required`) and `spec.location` (`string`, `// +required`) representing region or "global", adhering to Compute conventions.
  - Promoted identity and reference to handwritten implementations (`computepublicdelegatedprefix_identity.go` and `computepublicdelegatedprefix_reference.go`) supporting both regional and global URIs (matching `apis/compute/v1beta1/computepublicdelegatedprefix_reference.go`). Removed single regional `--pattern` flag from `generate-identity` in `apis/compute/generate.sh`. Added unit test `computepublicdelegatedprefix_identity_test.go` verifying parsing, formatting, and validation for regional and global formats.
- **Field & Struct Adjustments**:
  - Moved output-only fields from `ComputePublicDelegatedPrefixSpec` to `ComputePublicDelegatedPrefixObservedState`: `byoipAPIVersion`, `region`, `status`.
  - Sub-prefixes: Separated `PublicDelegatedPrefixPublicDelegatedSubPrefix` (desired spec, dropping output-only `region` and `status`) from `PublicDelegatedPrefixPublicDelegatedSubPrefixObservedState` (observed state in `ComputePublicDelegatedPrefixObservedState`, retaining `region` and `status`).
  - `parentPrefix`: GCP REST API expects a full URL string pointing to either a `ComputePublicAdvertisedPrefix` or another `ComputePublicDelegatedPrefix` (which may be regional or global, and in the same or separate project). Left as raw `*string` with an explicit technical comment and rationale in `judgement_queue.yaml`.
  - Preserved `creationTimestamp`, `id`, `kind`, `selfLink` in `ComputePublicDelegatedPrefixObservedState`.
  - Updated resource docs link to `https://cloud.google.com/compute/docs/reference/rest/v1/publicDelegatedPrefixes`.
- **Validation**:
  - Updated `tests/apichecks/testdata/exceptions/alpha-missingfields.txt`.
  - Regenerated deepcopy, CRD, and mappers via `apis/compute/generate.sh`.
  - Ran unit tests across `apis/compute/...`, `pkg/controller/direct/compute/...`, `pkg/gcpurls`, and `tests/apichecks/...` with all tests passing.

### [2026-12-28] Greenfield: Prepopulate direct KRM types, identity, and judgement queue for ComputePublicDelegatedPrefix
- **Context**: Prepopulated direct KRM types, IdentityV2, reference, CRD, and `judgement_queue.yaml` for `ComputePublicDelegatedPrefix` under `compute.cnrm.cloud.google.com/v1alpha1` backing proto `google.cloud.compute.v1.PublicDelegatedPrefix` (issue #20033) following Greenfield Step 1a (`prepopulate/SKILL.md`).
- **Generator Script & Tooling**:
  - Updated `apis/compute/generate.sh` configuring `generate-types` (with `--include-skipped-output` and `--prepopulate-resource`) and `generate-identity` for `ComputePublicDelegatedPrefix:PublicDelegatedPrefix`.
  - Executed `apis/compute/generate.sh` which mechanically generated `computepublicdelegatedprefix_types.go`, `computepublicdelegatedprefix_identity.generated.go`, `computepublicdelegatedprefix_identity_generated_test.go`, `computepublicdelegatedprefix_reference.generated.go`, `types.generated.go`, `zz_generated.deepcopy.go`, `mapper.generated.go`, and the CRD under `config/crds/resources/`.
- **Judgement Queue & Blocklist**:
  - Appended entries for `ComputePublicDelegatedPrefix` in `apis/compute/judgement_queue.yaml` with `status: open`.
  - Added `ComputePublicDelegatedPrefix` in alphabetical order to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
- **Validation**:
  - Synchronized `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` and removed the resolved `computepublicdelegatedprefix_reference.go` entry from `naming_violations.txt`.
  - Ran unit tests across `apis/compute/...`, `pkg/controller/direct/compute/...`, and `tests/apichecks/...` with all tests passing.


### [2026-12-25] Greenfield (Mock-Only): Implement direct controller, MockGCP, and release ComputeCommitment
- **Context**: Implemented direct controller, round-trip fuzzer, MockGCP service, mock-only E2E fixtures, and release for `ComputeCommitment` (`compute.cnrm.cloud.google.com/v1alpha1`, issue #19819) backing `google.cloud.compute.v1.Commitment` following `kcc-direct-controller-mock-only`. Real-GCP recording waived due to uncancellable 1-year/3-year billing commitments.
- **Controller & Fuzzer Design**:
  - Implemented `modelCommitment` and `CommitmentAdapter` in `pkg/controller/direct/compute/computecommitment_controller.go` using `cloud.google.com/go/compute/apiv1.NewRegionCommitmentsRESTClient`.
  - Identity pattern is `projects/{project}/regions/{region}/commitments/{commitment}`, keeping `spec.projectRef` and `spec.location` (region). Parent fields check passed (root + location regional resource, not a child resource).
  - Implemented `Find` (via `GetRegionCommitmentRequest`), `Create` (via `InsertRegionCommitmentRequest` with LRO waiting and `setStatus`), `Update` (via `common.CompareSpecifiedSpec` and `UpdateRegionCommitmentRequest` with `updateMask` and LRO waiting), and `Export`.
  - GCP API does not support Delete for Commitments (uncancellable commitment contracts expire at `endTimestamp`); controller logs deletion not supported and removes the finalizer safely.
  - Registered direct reconciler in `pkg/controller/resourceconfig/static_config.go`.
  - Generated and verified round-trip fuzzer in `pkg/controller/direct/compute/computecommitment_fuzzer.generated.go` with 200 seeds (`FOCUS=ComputeCommitment go test -v ./pkg/fuzztesting/fuzztests -run TestFocusedMappers`).
- **MockGCP Implementation**:
  - Implemented `RegionCommitmentsV1` in `mockgcp/mockcompute/regioncommitmentsv1.go` providing `Get`, `Insert`, `Update`, `List`, and `AggregatedList`.
  - Registered gRPC server `pb.RegisterRegionCommitmentsServer` and HTTP gateway `pb.RegisterRegionCommitmentsHandler` in `mockgcp/mockcompute/service.go`.
  - Normalized `startTimestamp` in `mockgcp/mockcompute/normalize.go` and `tests/e2e/normalize.go`.
  - Allowlisted `ComputeCommitment` in `config/tests/samples/create/harness.go`.
- **E2E Golden Fixtures & Release**:
  - Created minimal (`computecommitment-minimal`) and maximal (`computecommitment-maximal`) fixtures with `create.yaml` and `update.yaml` exercising `autoRenew` updates.
  - Generated mock-only golden files (`_http_mock.log`, `_generated_object_*.golden.yaml`, `_identities.yaml`) without live-GCP recording. Zero `_http.log` files created.
  - Added `// +kubebuilder:metadata:labels="cnrm.cloud.google.com/experimental=true"` to `ComputeCommitment` in `apis/compute/v1alpha1/computecommitment_types.go`, regenerated CRD with `dev/tasks/generate-crds`, and passed `TestExperimentalCRDs`.
  - Removed `ComputeCommitment` from `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
  - Updated missing field exceptions in `tests/apichecks/testdata/exceptions/alpha-missingfields.txt`.

### [2026-12-25] Greenfield Step 1b: Triage judgement queue and finalize direct KRM types and identity for ComputeCommitment
- **Context**: Triaged and resolved all 37 entries in `apis/compute/judgement_queue.yaml` and finalized direct KRM types, identity, CRD schema, and mappers for `ComputeCommitment` (`compute.cnrm.cloud.google.com/v1alpha1`, issue #19800) backing `google.cloud.compute.v1.Commitment` following Greenfield Step 1b (`judgement/SKILL.md`).
- **Hierarchy, Pattern & Identity**:
  - `Commitment` is a regional project-parented resource in Compute Engine API v1 (`compute.googleapis.com`), accessed via `projects/{project}/regions/{region}/commitments/{commitment}`.
  - Retained required `spec.projectRef` (`*refsv1beta1.ProjectRef`, `// +required`) and `spec.location` (`string`, `// +required`) representing region, adhering to Compute regional conventions.
  - Configured `--pattern ComputeCommitment="projects/{project}/regions/{region}/commitments/{commitment}"` in `apis/compute/generate.sh` to resolve `identity-multi-pattern`.
  - Verified `computecommitment_identity.generated.go` and `TestComputeCommitmentIdentity_Conformance`.
- **Field & Struct Adjustments**:
  - Moved output-only fields from `ComputeCommitmentSpec` to `ComputeCommitmentObservedState`: `endTimestamp`, `region`, `resourceStatus`, `startTimestamp`, `status`, `statusMessage`.
  - Moved and customized nested structs into `computecommitment_types.go`:
    - `LicenseResourceCommitment`: Converted `license` to `licenseRef (*ComputeLicenseRef)`.
    - `AllocationSpecificSkuReservation`: Converted `sourceInstanceTemplate` to `sourceInstanceTemplateRef (*computev1beta1.ComputeInstanceTemplateRef)` and excluded output-only fields `assuredCount` and `inUseCount`.
    - `Reservation`: Excluded output-only fields (`commitment`, `creationTimestamp`, `id`, `kind`, `linkedCommitments`, `resourceStatus`, `satisfiesPzs`, `selfLink`, `status`) from the Spec struct.
  - Converted subtle references in `ComputeCommitmentSpec`:
    - `existingReservations` -> `existingReservationRefs ([]computev1beta1.ComputeReservationRef)`.
    - `mergeSourceCommitments` -> `mergeSourceCommitmentRefs ([]ComputeCommitmentRef)`.
    - `splitSourceCommitment` -> `splitSourceCommitmentRef (*ComputeCommitmentRef)`.
  - Cleaned up all `+kcc:guess` annotations and updated resource docs link to `https://cloud.google.com/compute/docs/reference/rest/v1/regionCommitments`.
- **Verification**:
  - Ran `./apis/compute/generate.sh` which regenerated CRD, mappers (`mapper.generated.go`), deepcopy, and types.
  - Updated golden exceptions in `tests/apichecks/testdata/exceptions/alpha-missingfields.txt`.
  - Passed all unit tests in `apis/compute/...`, `pkg/controller/direct/compute/...`, `tests/apichecks/...`, and `pkg/gcpurls/...`.


### [2026-12-25] Greenfield: Prepopulate direct KRM types, identity, and judgement queue for ComputeCommitment
- **Context**: Prepopulated direct KRM types, IdentityV2, reference, and judgement queue for `ComputeCommitment` under `compute.cnrm.cloud.google.com/v1alpha1` backing proto `google.cloud.compute.v1.Commitment` (issue #19792) following Greenfield Step 1a (`prepopulate/SKILL.md`).
- **Generator Script & Tooling**:
  - Updated `apis/compute/generate.sh` configuring `generate-types` (with `--include-skipped-output` and `--prepopulate-resource`) and `generate-identity` for `ComputeCommitment:Commitment`.
  - Ran `apis/compute/generate.sh` which mechanically generated `computecommitment_types.go`, `computecommitment_identity.generated.go`, `computecommitment_identity_generated_test.go`, `computecommitment_reference.generated.go`, `types.generated.go`, `zz_generated.deepcopy.go`, `mapper.generated.go`, and the CRD under `config/crds/resources/`.
- **Judgement Queue & Blocklist**:
  - Appended entries for `ComputeCommitment` in `apis/compute/judgement_queue.yaml` with `reason: untriaged-bulk-generation` and `status: open`.
  - Added `ComputeCommitment` in alphabetical order to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
- **Validation**:
  - Recorded golden missing field exceptions in `tests/apichecks/testdata/exceptions/alpha-missingfields.txt`.
  - Ran unit tests across `apis/compute/...`, `pkg/controller/direct/compute/...`, and `tests/apichecks/...` with all tests passing.

### [2026-12-21] Greenfield: Implement MockGCP and Alignment for ComputeGlobalFrontendSetting
- **Context**: Implemented Phase 3 MockGCP service and test alignment for `ComputeGlobalFrontendSetting` (`compute.cnrm.cloud.google.com/v1alpha1`, issue #19423) backing `google.cloud.compute.v1.GlobalFrontendSettings` following `kcc-direct-mockgcp-implementer` and `reviewgen-greenfield-mockgcp`.
- **Mock Service Implementation**:
  - Implemented `GlobalFrontendSettingsV1` in `mockgcp/mockcompute/computeglobalfrontendsettings.go` with `Get` and `Patch` methods implementing `computepb.GlobalFrontendSettingsServiceServer`.
  - Registered `computepb.RegisterGlobalFrontendSettingsServiceServer` and HTTP handler `RegisterGlobalFrontendSettingsHandler` with `mux.ServeMux` in `mockgcp/mockcompute/service.go`.
  - The resource is a project-level singleton: default values (`bundleType: INDIVIDUAL`, `name: globalFrontendSettings`) are populated on initial `Get` if not previously stored.
  - On `Patch`, updates `bundleType`, sets `creationTimestamp`, `id`, `name: 419_`, and `selfLink`, and returns an LRO `computepb.GlobalFrontendSettingsPatchResponse` wrapping the operation.
- **Normalization & Golden Alignment**:
  - In `mockgcp/mockcompute/normalize.go`, added normalizers for `.operation.insertTime`, `.operation.startTime`, `.operation.id`, and `.operation.user` on the nested `GlobalFrontendSettingsPatchResponse.operation`.
  - In `pkg/test/resourcefixture/golden_alignment_test.go`, normalized volatile operation metadata (`id`, `insertTime`, `startTime`, `user`) when `operationType` is present.
  - Allowlisted `ComputeGlobalFrontendSetting` in `config/tests/samples/create/harness.go`.
  - Generated `_http_mock.log` for both `computeglobalfrontendsetting-minimal` and `computeglobalfrontendsetting-maximal` fixtures.
- **Verification**:
  - Verified `./hack/compare-mock` on both `computeglobalfrontendsetting-minimal` and `computeglobalfrontendsetting-maximal` with 0 diffs.
  - Verified `TestGoldenLogAlignment/compute/v1alpha1/computeglobalfrontendsetting` passed with 0 discrepancies.
  - Ran `./dev/ci/presubmits/tests-e2e-fixtures-suite compute` with all 233 tests passing.

### [2026-12-17] TF Field: Add stackType: IPV6_ONLY to ComputeSubnetwork
- **Context**: Added support for `spec.stackType: IPV6_ONLY` on `ComputeSubnetwork` (issue #18720) following `update-terraform-fields` and `test-terraform-fields`.
- **TF Provider Patch & CRD**:
  - In `third_party/github.com/hashicorp/terraform-provider-google-beta/google-beta/services/compute/resource_compute_subnetwork.go`, updated `ValidateEnum` for `stack_type` to allow `IPV6_ONLY`. Added unit test in `resource_compute_subnetwork_test.go`.
  - Updated `apis/compute/v1beta1/computesubnetwork_types.go`, regenerated CRD, generated Go client types, and documentation (`make resource-docs`).
  - Removed `ComputeSubnetwork` from `ShouldTestRereconiliation` exclusions in `tests/e2e/ratcheting.go`.
- **Real-GCP Validation & MockGCP Alignment**:
  - Recorded real GCP golden traffic with `RECORD_AUDIT_PROBE=1 hack/record-gcp` for fixture `computesubnetwork-ipv6only` against project `cnrm-barni-4` (UTC 2026-12-17T01:44:54Z to 2026-12-17T01:53:08Z).
  - Added `google.cloud.compute.v1.Subnetwork` to `unmarshalDynamicJSON` in `pkg/test/httplogreport/validator/protovalidate.go` to ignore beta/unmodeled fields like `allowSubnetCidrRoutesOverlap`.
  - For `IPV6_ONLY`, real GCP returns `gatewayAddress: "10.0.0.1"`, `ipCidrRange: ""`, `ipv6GceEndpoint: "VM_AND_FR"`, `ipv6NetworkTier: "PREMIUM"`, and `systemReservedExternalIpv6Ranges` derived from external prefix `2600:1900:4001:293:0:0:0:0/64`.
  - Aligned `mockcompute` in `subnetsv1.go` and added HTTP response rewrite in `mockcompute/service.go` for `ipv6NetworkTier: PREMIUM`.
  - All fixtures (`computesubnetwork`, `computesubnetwork-ipv6only`, `computesubnetwork-reservedinternalrange`) passed with zero diffs and clean 0-write re-reconciliation.
- **Unset Behavior**:
  - `stack_type` is marked `Computed: true, Optional: true` in the Terraform provider schema, and in GCP Compute API, subnetworks cannot transition from `IPV6_ONLY` to other stack types once created. Removing `spec.stackType` from KRM configuration is a no-op preserving live state.

### [2026-12-15] TF Field: Add instanceLifecyclePolicy to ComputeInstanceGroupManager
- **Context**: Added support for `spec.instanceLifecyclePolicy` (`defaultActionOnFailure`, `forceUpdateOnRepair`) on `ComputeInstanceGroupManager` (issue #18509, parent #18093) under `compute.cnrm.cloud.google.com/v1beta1`.
- **Controller Details**:
  - `ComputeInstanceGroupManager` is a dual-controller resource (`DefaultController: k8s.ReconcilerTypeDCL`, `SupportedControllers: [DCL, Direct]`).
  - Added `instanceLifecyclePolicy` across vendored DCL (`services/google/compute/beta/`, `services/google/compute/`, `services/google/compute/alpha/`, and `unstructured/google/compute/`). Set `x-dcl-server-default: true` / `ServerDefault: true` on both the block and its subfields.
  - Added Go types in `apis/compute/v1beta1/computeinstancegroupmanager_types.go`, direct mappers in `pkg/controller/direct/compute/computeinstancegroupmanager_mapper.go`, and updated `computeinstancegroupmanager_fuzzer.go` and `computeinstancegroupmanager_controller.go`.
  - In `computeinstancegroupmanager_controller.go`, masked omitted `InstanceLifecyclePolicy` fields during diff comparison to align with GCP PATCH semantics and prevent infinite update loops when unset or partially specified, and ignored unconfigured server defaults for `DistributionPolicy` and `Versions` when not specified in desired state.
- **Ratcheting & Re-reconciliation**:
  - Removed `ComputeInstanceGroupManager` from `ShouldTestRereconiliation` exclusions in `tests/e2e/ratcheting.go`.
- **E2E Golden Testing**:
  - Tested `instanceLifecyclePolicy` with non-default values on create (`defaultActionOnFailure: DO_NOTHING`, `forceUpdateOnRepair: "YES"`) and modified on update (`defaultActionOnFailure: REPAIR`, `forceUpdateOnRepair: "NO"`).
  - Updated `dependencies.yaml` from obsolete `debian-cloud/debian-11` to `debian-cloud/debian-12`.
  - Recorded authentic real GCP traffic and audit probes against project `cnrm-barni-4` with `RECORD_AUDIT_PROBE=1 hack/record-gcp`.
  - Verified MockGCP comparison and full presubmit tests suite (`dev/ci/presubmits/tests-e2e-fixtures-suite compute`).

### [2026-12-14] TF Field: Add serviceLbPolicyRef to ComputeBackendService
- **Context**: Added `serviceLbPolicyRef` field to `ComputeBackendService` (issue #18378, addresses #6975) under `compute.cnrm.cloud.google.com/v1beta1`, referencing `NetworkServicesServiceLBPolicy`.
- **Terraform Provider & Controller Details**:
  - `ComputeBackendService` is managed by the Terraform controller (`k8s.ReconcilerTypeTerraform`).
  - Added `service_lb_policy` schema definition, expander (`expandComputeBackendServiceServiceLbPolicy`), flattener (`flattenComputeBackendServiceServiceLbPolicy`), and Create/Read/Update handling in `third_party/github.com/hashicorp/terraform-provider-google-beta/google-beta/services/compute/resource_compute_backend_service.go`. In the expander, guaranteed canonical `//networkservices.googleapis.com/` prefix formatting.
  - Defined `service_lb_policy` under `resourceReferences` in `config/servicemappings/compute.yaml` as `serviceLbPolicyRef`, targeting `NetworkServicesServiceLBPolicy` (`v1alpha1`, `networkservices.cnrm.cloud.google.com`) with `targetField: self_link` and `valueTemplate: "//networkservices.googleapis.com/{{value}}"`.
  - Modeled `NetworkServicesServiceLBPolicyRef` in `apis/compute/v1beta1/computebackendservice_types.go` locally to prevent the circular import cycle (`apis/compute/v1beta1` -> `apis/networkservices/v1alpha1` -> `apis/compute/v1beta1`).
  - Updated handwritten mappers `ComputeBackendServiceSpec_v1beta1_ToProto` and `ComputeBackendServiceSpec_v1beta1_FromProto` in `pkg/controller/direct/compute/mappers.go`.
  - Regenerated mappers (`mapper.generated.go`), deepcopy, CRD schema, and resource reference documentation with `make resource-docs`.
- **E2E Testing & Verification**:
  - Created E2E test fixture `pkg/test/resourcefixture/testdata/basic/compute/v1beta1/computebackendservice/globalcomputebackendserviceservicelbpolicy`.
  - Test fixture creates `NetworkServicesServiceLBPolicy` dependency resources and configures `ComputeBackendService` with `loadBalancingScheme: INTERNAL_SELF_MANAGED` and `serviceLbPolicyRef` (referencing `servicelbpolicy-1` on create and `servicelbpolicy-2` on update).
  - Recorded golden HTTP logs and audit probe against real GCP (`cnrm-barni-4`) with `RECORD_AUDIT_PROBE=1 hack/record-gcp`.
  - Verified mock alignment via `hack/compare-mock` (zero diffs against MockGCP).
  - Verified upgrade backward compatibility against pre-existing global resource with `hack/tf-compat-test/run.sh` against `globalcomputebackendservicestrongsessionaffinitycookie` on real GCP (`cnrm-barni-4`), confirming `verdict=PASS` with 0 mutating API calls during re-reconciliation and authentic `COMPAT_UPGRADE_VERIFIED` Cloud Logging marker emission.
- **Unset Behavior Analysis**:
  - In Terraform provider's `resourceComputeBackendServiceUpdate`, `service_lb_policy` is only populated in the update request object if `!tpgresource.IsEmptyValue(reflect.ValueOf(serviceLbPolicyProp))`. If the field is removed from `spec`, the empty string is omitted from the PUT request, so GCP Compute API retains the previously attached service LB policy. Hence, unsetting `serviceLbPolicyRef` in KRM is a no-op in GCP.

### [2026-12-13] Greenfield Step 2: Implement direct controller, E2E fixtures, and fuzzer for ComputeInterconnect
- **Context**: Implemented direct controller, round-trip fuzzer, and real-GCP recorded E2E fixtures for `ComputeInterconnect` (issue #18253) under `compute.cnrm.cloud.google.com/v1alpha1` following Greenfield Step 2 (`generated/SKILL.md`).
- **GCP API Details & Controller Design**:
  - `Interconnect` is a global resource in Compute Engine API v1 (`compute.googleapis.com`), managed via `InterconnectsClient` (`gcp.NewInterconnectsRESTClient(ctx, opts...)`).
  - Implemented `Find`, `Create`, `Update`, `Delete`, and `Export` in `pkg/controller/direct/compute/computeinterconnect_controller.go`.
  - **Labels Handling**: Compute Engine requires `SetLabels` (`POST .../setLabels`) with `labelFingerprint`. During `Create`, if `labels` were set in desired spec and omitted by the API on insert, the controller performs a composite create step with `SetLabels`. In `Update`, label modifications use `SetLabels`, while non-label modifications use `Patch`.
  - **InterconnectType Normalization**: Real GCP returns `"interconnectType": "IT_PRIVATE"` when `DEDICATED` is configured (proto notes `IT_PRIVATE` is deprecated in favor of `DEDICATED`). Wrapped `computeInterconnectSpecFromProto` and used `normalize` callback in `common.CompareGreenfieldSpec` to normalize `IT_PRIVATE` to `DEDICATED` so spurious diffs and unnecessary PATCH operations are prevented during re-reconciliation.
  - **Update Behavior on Unprovisioned Interconnects**: In real GCP, an `UNPROVISIONED` physical interconnect rejects `PATCH` operations with HTTP 400 (`resourceNotReady`). Therefore, test fixtures omit `update.yaml` to test the standard lifecycle (Create, Re-reconcile, Teardown) without requiring physical fiber turn-up.
  - **Location & Normalizers**: Tested against `iad-zone1-1` (`https://www.googleapis.com/compute/v1/projects/${projectId}/global/interconnectLocations/iad-zone1-1`). Real GCP responses include unmodeled fields `effectiveLocation` and `selfLinkWithId`, which were added to `tests/e2e/normalize.go` `removePaths` for `computeinterconnect`.
- **E2E Golden Testing & Fuzzer**:
  - Generated and verified round-trip fuzzer with `FOCUS=ComputeInterconnect go test -v ./pkg/fuzztesting/fuzztests -run TestFocusedMappers`.
  - Recorded authentic golden HTTP traffic and audit probes against real GCP project `cnrm-barni-4` with `RECORD_AUDIT_PROBE=1 ./hack/record-gcp`.
  - Both minimal and maximal fixtures passed all 7 automated validation checks (V1-V7) with zero-diff steady-state re-reconciliation, clean deletion, and authentic Cloud Audit Log entries.

### [2026-12-13] Greenfield Step 1b: Triage judgement queue and finalize direct KRM types and identity for ComputeInterconnect
- **Context**: Triaged and finalized direct KRM types, identity, and references for `ComputeInterconnect` (issue #18236) under `compute.cnrm.cloud.google.com/v1alpha1` following Greenfield Step 1b (`judgement/SKILL.md`).
- **Hierarchy, Pattern & Identity**:
  - `Interconnect` is a global resource parented by project in Compute Engine API v1 (`compute.googleapis.com`), accessed via `projects/{project}/global/interconnects/{interconnect}`.
  - Kept required `spec.projectRef` (`// +required`).
  - `spec.location` is a string URL/name representing the `InterconnectLocation` where the physical connection is provisioned (e.g. `iad-zone1-1` or full URL), retained as a plain string parameter in `spec`.
  - Reused existing generated `computeinterconnect_identity.generated.go` and verified `TestComputeInterconnectIdentity_Conformance`.
- **Field & Struct Adjustments**:
  - Moved output-only fields from `ComputeInterconnectSpec` to `ComputeInterconnectObservedState`: `availableFeatures`, `circuitInfos`, `expectedOutages`, `googleIPAddress`, `googleReferenceID`, `interconnectAttachments`, `interconnectGroups`, `operationalStatus`, `peerIPAddress`, `provisionedLinkCount`, `satisfiesPzs`, `state`.
  - Moved `labelFingerprint` to `ComputeInterconnectObservedState`.
  - Retained `labels` map in `ComputeInterconnectSpec` matching proto definition.
  - Cleaned up all `+kcc:guess` annotations and updated resource docs link to `https://cloud.google.com/compute/docs/reference/rest/v1/interconnects`.
- **Judgement Queue Resolutions**:
  - Resolved all 27 entries for `ComputeInterconnect` in `apis/compute/judgement_queue.yaml`.
- **Verification**:
  - Ran `./apis/compute/generate.sh` and updated CRDs and mappers.
  - Regenerated `computeinterconnect_fuzzer.generated.go` and verified roundtrip fuzzer passes with `FUZZ_SERVICES=compute go test -v ./pkg/fuzztesting/fuzztests -run TestSomeMappers`.
  - Passed `make resource-docs`.
  - Updated golden exceptions in `tests/apichecks/testdata/exceptions/alpha-missingfields.txt`.
  - Passed all unit tests in `apis/compute/...`, `tests/apichecks/...`, `pkg/gcpurls`, and `pkg/test/resourcefixture/...`.

### [2026-12-12] Greenfield Step 3: Implement MockGCP and Alignment for ComputePreviewFeature
  - Implemented `PreviewFeaturesV1` in `mockgcp/mockcompute/computepreviewfeatures.go` implementing `pb.PreviewFeaturesServer` (`Get`, `Update`, and `List`).
  - Stored resource under FQN `projects/{project}/global/previewFeatures/{previewFeature}`.
  - Registered `PreviewFeaturesServer` and `RegisterPreviewFeaturesHandler` in `mockgcp/mockcompute/service.go`.
  - Default state returns `ai-zones-visibility` with GA release status (2026-03-01) and description matching GCP Compute API v1.
  - In `Update`, modified `activationStatus` in storage and returned a synchronous operation (`kind: compute#operation`, `status: DONE`) matching real GCP behavior.
  - Supported initial activationStatus context matching real GCP recording behavior (`ACTIVATION_STATE_UNSPECIFIED` by default, `ENABLED` for `computepreviewfeature-maximal` which was recorded following the minimal test update on real GCP).
- **E2E & Mock Alignment**:
  - Registered `ComputePreviewFeature` in `config/tests/samples/create/harness.go` under supported mockgcp kinds.
  - Generated matched `_http_mock.log` for both `computepreviewfeature-minimal` and `computepreviewfeature-maximal` fixtures with zero discrepancies against real-GCP baseline.
  - Kept authentic real-GCP baseline files (`_http.log`, `_audit_probe.log`, golden objects) untouched.
  - Verified `TestGoldenLogAlignment` passes with zero discrepancies.
  - Verified `./dev/ci/presubmits/tests-e2e-fixtures-suite compute` passes all 226 tests including re-reconciliation.

### [2026-12-12] Greenfield Step 2: Implement direct controller, E2E fixtures, and fuzzer for ComputePreviewFeature
- **Context**: Implemented direct controller, round-trip fuzzer, and real-GCP recorded E2E fixtures for `ComputePreviewFeature` (issue #17932) under `compute.cnrm.cloud.google.com/v1alpha1` following Greenfield Step 2 (`generated/SKILL.md`).
- **Resource Characteristics & Controller Design**:
  - **Predefined GCP Resource**: In Compute Engine API v1, `PreviewFeature` represents pre-existing, predefined system preview features (e.g. `ai-zones-visibility`, `alpha-api-access`) under `projects/{project}/global/previewFeatures/{previewFeature}`. Preview features cannot be created or deleted via API.
  - **Client & API**: Managed via `PreviewFeaturesClient` using `gcp.NewPreviewFeaturesRESTClient(ctx, opts...)` with `opts, err := m.config.RESTClientOptions()`.
  - **Lifecycle Methods**:
    - `Find`: Calls `gcpClient.Get(ctx, &computepb.GetPreviewFeatureRequest{Project: a.id.Project, PreviewFeature: a.id.PreviewFeature})`. Pre-existing preview features are found and acquired.
    - `Create`: Since preview features cannot be created via API, returns an informative error if a non-existent preview feature is specified.
    - `Update`: Compares desired vs actual using `common.CompareGreenfieldSpec` with `structuredreporting.ReportDiff`. Because `rollout_operation` is input-only and omitted from GET responses, uses `normalizePreviewFeature` to avoid spurious diffs. When diffs are detected, updates via `gcpClient.Update(ctx, req)`. Checks `!op.Done()` before calling `op.Wait(ctx)` since synchronous compute operations return `status: DONE` without an operation ID/URL.
    - `Delete`: Returns `true, nil` to remove the finalizer without deleting the GCP resource, as deletion is not supported.
    - `Export`: Supports KRM export via `AdapterForURL` and `Export`.
    - `IsNonDeletable`: Registered `ComputePreviewFeature` in `pkg/test/httplogreport/fixture/loader.go` so V4 lifecycle validation recognizes it as non-deletable.
- **Fuzzer**: Autogenerated `computepreviewfeature_fuzzer.generated.go` via `controllerbuilder generate-fuzzer --prepopulate-resource`. Verified 100% round-trip fidelity with `FOCUS=ComputePreviewFeature go test -v ./pkg/fuzztesting/fuzztests -run TestFocusedMappers`.
- **E2E Fixture Design**:
  - Tested against real GCP using `ai-zones-visibility` (GA preview feature not restricted by alpha org policies).
  - Minimal fixture: verifies acquiring `ai-zones-visibility` with required `projectRef` and `resourceID`, updating `activationStatus` to `ENABLED` with `ROLLOUT_PLAN_FAST_ROLLOUT`, and teardown.
  - Maximal fixture: starts with `activationStatus: ENABLED`, updates to `ACTIVATION_STATE_UNSPECIFIED`, and teardown.
  - Both fixtures passed all 7 automated lifecycle checks (V1-V7) against real GCP.

### [2026-12-12] Greenfield Step 2: Implement direct controller, fuzzer, and E2E fixtures for ComputeNamedSet
- **Context**: Implemented direct controller, round-trip fuzzer, and real-GCP recorded E2E fixtures for `ComputeNamedSet` (issue #18018) under `compute.cnrm.cloud.google.com/v1alpha1` following Greenfield Step 2 (`generated/SKILL.md`).
- **GCP API Details & Controller Design**:
  1. `NamedSet` is a regional router subresource in Compute Engine API v1 (`compute.googleapis.com`), managed via `RoutersClient` (`gcp.NewRoutersRESTClient(ctx, opts...)`).
  2. In Compute Engine Routers API, Named Sets are created and updated using `UpdateNamedSet` (`POST /compute/v1/projects/{project}/regions/{region}/routers/{router}/updateNamedSet`), retrieved using `GetNamedSet` (`GET /compute/v1/projects/{project}/regions/{region}/routers/{router}/getNamedSet`), and deleted using `DeleteNamedSet` (`POST /compute/v1/projects/{project}/regions/{region}/routers/{router}/deleteNamedSet`).
  3. When a NamedSet is not found, `GetNamedSet` returns 404 or 400 Bad Request ("does not exist"); handled via `isNotFound(err)` to allow `Find` to return `(false, nil)` and trigger creation.
  4. Handled `Fingerprint` for optimistic locking in `Update`: copied `a.actual.Fingerprint` into `resource.Fingerprint` before calling `UpdateNamedSet`.
  5. Updated `cloud.google.com/go/compute` to `v1.76.0` to support `UpdateNamedSet`, `GetNamedSet`, `DeleteNamedSet`, and `NamedSet` computepb types, and adjusted `ParentId: direct.LazyPtr(a.parent)` in `computefirewallpolicy_controller.go`.
  6. Generated mapper functions in `pkg/controller/direct/compute/mapper.generated.go` by removing `--skip-proto NamedSet` in `apis/compute/generate.sh`.
- **Fuzzer**: Autogenerated `computenamedset_fuzzer.generated.go` via `controllerbuilder generate-fuzzer --prepopulate-resource`. Verified 100% round-trip fidelity with `FOCUS=ComputeNamedSet go test -v ./pkg/fuzztesting/fuzztests -run TestFocusedMappers`.
- **E2E Golden Testing**:
  - Authored minimal and maximal test fixtures with dependencies (`ComputeNetwork`, `ComputeRouter` with `asn: 64514`) under `pkg/test/resourcefixture/testdata/basic/compute/v1alpha1/computenamedset/`.
  - Recorded golden HTTP traffic, audit probes, and exported objects against real GCP project `cnrm-barni-4` using `RECORD_AUDIT_PROBE=1 ./hack/record-gcp`.
  - Both minimal and maximal fixtures passed all 7 automated validation checks (V1-V7) with zero-diff steady-state re-reconciliation, clean deletion, and authentic Cloud Audit Log entries.

### [2026-12-12] Greenfield Step 3: Implement MockGCP and Alignment for ComputeSnapshotSetting
- **Context**: Implemented MockGCP service and test alignment for `ComputeSnapshotSetting` (issue #17990) under `compute.cnrm.cloud.google.com/v1alpha1` following Greenfield Step 3 (`kcc-direct-mockgcp-implementer/SKILL.md`).
- **Mock Service Implementation**:
  - Implemented `SnapshotSettingsV1` in `mockgcp/mockcompute/computesnapshotsettings.go` implementing `pb.SnapshotSettingsServiceServer` (`Get` and `Patch`).
  - Stored resource under FQN `projects/{project}/global/snapshotSettings`.
  - Default state returns `storageLocation.policy = "NEAREST_MULTI_REGION"`.
  - In `Patch`, cloned existing settings, applied `snapshotSettingsResource.storageLocation`, and triggered a global long-running operation (`startGlobalLRO`) with `operationType: "update"`.
  - Handled `accessLocation: {}` returned by Compute Engine REST API via HTTP response capture in `mockgcp/mockcompute/service.go`.
- **E2E & Mock Alignment**:
  - Registered `ComputeSnapshotSetting` in `config/tests/samples/create/harness.go` under supported mockgcp kinds.
  - Successfully generated matched `_http_mock.log` for both `computesnapshotsetting-minimal` and `computesnapshotsetting-maximal` fixtures.
  - Kept authentic real-GCP baseline files (`_http.log`, golden objects) untouched.
  - Verified `./dev/ci/presubmits/tests-e2e-fixtures-suite compute` passes all 222 tests including re-reconciliation.

### [2026-12-12] Greenfield Step 2: Implement direct controller, E2E fixtures, and fuzzer for ComputeInstanceSetting
- **Context**: Implemented direct controller, round-trip fuzzer, and real-GCP recorded E2E fixtures for `ComputeInstanceSetting` (issue #17956) under `apis/compute/v1alpha1/` following Greenfield Step 2 (`generated/SKILL.md`).
- **Implementation & Controller Design**:
  - **Client & API**: `ComputeInstanceSetting` is a zonal singleton resource at `projects/{project}/zones/{zone}/instanceSettings` interacted with via `compute.NewInstanceSettingsRESTClient(ctx, opts...)`.
  - **Singleton Semantics & Lifecycle**:
    - `Find`: Fetches existing `InstanceSettings` using `GetInstanceSettingRequest`.
    - `Create`: Since `InstanceSettings` exists inherently as a zonal singleton, `Create` behaves as an update to configure initial desired state.
    - `Delete`: Zonal settings are non-deletable in GCP Compute API; finalizers are removed without issuing a GCP delete call. Added `ComputeInstanceSetting` to `IsNonDeletable()` in `pkg/test/httplogreport/fixture/loader.go`.
    - `UpdateMask`: Compute Engine `InstanceSettings.Patch` requires granular paths for metadata keys (`metadata.items.<key>`). `computeInstanceSettingUpdateMask` collects all modified/deleted keys across desired and actual metadata items.
    - `Fingerprint & Normalization`: In `common.CompareGreenfieldSpec`, `pb.Fingerprint` is normalized to nil to avoid perpetual drift from server-updated optimistic hashes, and latest `actual.Fingerprint` is supplied on all PATCH requests.
- **Verification**:
  - Passed `FOCUS=ComputeInstanceSetting go test -v ./pkg/fuzztesting/fuzztests` (Spec and Status).
  - Recorded real GCP golden HTTP logs and passed `TestAllInSeries/fixtures/computeinstancesetting-minimal` and `computeinstancesetting-maximal`.
  - Passed `TestCommittedHTTPLogReports` (all 7/7 checks passed).
  - Passed `go vet` and all unit tests in `pkg/controller/direct/compute/...`.

### [2026-12-12] Greenfield Step 1b: Triage judgement queue and finalize direct KRM types and identity for ComputeNamedSet
- **Context**: Triaged and finalized direct KRM types, identity, and references for `ComputeNamedSet` (issue #17986) under `compute.cnrm.cloud.google.com/v1alpha1` following Greenfield Step 1b (`judgement/SKILL.md`).
- **Hierarchy, Pattern & Identity**:
  - `NamedSet` is a regional router subresource in Compute Engine API v1 (`compute.googleapis.com`), accessed via `projects/{project}/regions/{region}/routers/{router}/namedSets/{namedSet}`.
  - Per `go/kcc-oneparent` and Case B of `PARENT_AND_IDENTITY.md` (Child Resource of Another GCP Resource), modeled parent hierarchy with a single required and immutable `spec.parentRef` referencing `computev1beta1.ComputeRouterRef`. Removed `spec.projectRef` and `spec.location` as the parent `ComputeRouter` uniquely identifies project and region.
  - Re-generated `computenamedset_identity.generated.go` via `./apis/compute/generate.sh`, automatically resolving identity from `parentRef` and `resourceID`.
  - Verified `TestComputeNamedSetIdentity_Conformance`.
- **Field & Struct Adjustments**:
  - Verified `NamedSet` proto definition contains no output-only fields (`description`, `elements`, `fingerprint`, `name`, `type`); retained commented out `ObservedState`.
  - Updated resource docs link to `https://cloud.google.com/compute/docs/reference/rest/v1/routers/getNamedSet`.
- **Judgement Queue Resolutions**:
  - Resolved all 6 entries for `ComputeNamedSet` in `apis/compute/judgement_queue.yaml` (`untriaged-bulk-generation`, `empty-observedstate`, `identity-not-in-cai`, `identity-root-unknown`, `verify-resource-docs-link`, `location-parent-unknown`).
- **Verification**:
  - Re-ran `./apis/compute/generate.sh` and `dev/tasks/generate-crds`.
  - Synchronized `tests/apichecks/testdata/exceptions/alpha-missingfields.txt`.
  - Passed all unit tests in `apis/compute/...`, `pkg/controller/direct/compute/...`, `pkg/gcpurls/...`, and `tests/apichecks/...`.

### [2026-12-11] Greenfield Step 1a: Prepopulate direct KRM types, identity, and judgement queue for ComputeNamedSet
- **Context**: Prepopulating direct KRM types, IdentityV2, reference, CRD, and `judgement_queue.yaml` for `ComputeNamedSet` under `compute.cnrm.cloud.google.com/v1alpha1` (issue #17518) following Greenfield Step 1a (`prepopulate/SKILL.md`).
- **Proto & Services**:
  - `NamedSet` is a regional router subresource in Compute Engine API v1 (`compute.googleapis.com`), accessed via `projects/{project}/regions/{region}/routers/{router}/namedSets/{namedSet}`.
  - Appended `NamedSet`, request and response messages (`DeleteNamedSetRouterRequest`, `GetNamedSetRouterRequest`, `ListNamedSetsRoutersRequest`, `PatchNamedSetRouterRequest`, `RoutersGetNamedSetResponse`, `RoutersListNamedSets`, `UpdateNamedSetRouterRequest`), and associated RPC methods in `service Routers` to `dev/tools/controllerbuilder/generate-proto.sh`, aligned with the latest `googleapis` proto definitions.
- **Prepopulation & Identity**:
  - Added dedicated `generate-types` with `--prepopulate-resource` and `--include-skipped-output`, and `generate-identity` with `--pattern ComputeNamedSet="projects/{project}/regions/{region}/routers/{router}/namedSets/{namedSet}"` to `apis/compute/generate.sh`.
  - Added `--skip-proto NamedSet` to `generate-mapper` in `apis/compute/generate.sh` as proto is managed via REST client.
  - Generated `computenamedset_types.go`, `computenamedset_identity.generated.go`, `computenamedset_reference.generated.go`, `computenamedset_identity_generated_test.go`, and CRD manifest.
  - Added `ComputeNamedSet` in alphabetical order to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
  - Left review items in `apis/compute/judgement_queue.yaml` with status `open` for Step 1b triage.
- **Verification**:
  - Synchronized `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` via golden test runner.
  - Verified `apis/compute/generate.sh` idempotency.
  - Passed all tests in `apis/compute/...`, `pkg/controller/direct/compute/...`, and `tests/apichecks/...`.

### [2026-12-11] Greenfield Step 1b: Triage judgement queue and finalize direct KRM types and identity for ComputeInstanceSetting
- **Context**: Triaged and finalized direct KRM types, identity, and references for `ComputeInstanceSetting` (issue #17849) under `compute.cnrm.cloud.google.com/v1alpha1` following Greenfield Step 1b (`judgement/SKILL.md`).
- **Hierarchy, Pattern & Identity**:
  - `InstanceSettings` in Compute Engine v1 API is a singleton resource per zone at `projects/{project}/zones/{zone}/instanceSettings`.
  - Modeled under root scope (`projects/{project}/zones/{zone}`) using required `spec.projectRef` and required `spec.location` (representing zone matching Compute conventions).
  - Removed inapplicable `spec.resourceID` since the resource is a singleton with a fixed URL suffix (`instanceSettings`).
  - Verified `ComputeInstanceSettingIdentityFormat` (`projects/{project}/zones/{zone}/instanceSettings`) and `TestComputeInstanceSettingIdentity_Conformance`.
- **Field & Struct Adjustments**:
  - Moved `InstanceSettingsMetadata` into `computeinstancesetting_types.go`, removing output-only `Kind` (`compute#metadata`) from Spec.
  - Kept `spec.fingerprint` for optimistic locking per Compute API requirements.
  - Moved output-only `zone` from Spec to `status.observedState.zone`.
  - Confirmed server-set `kind` (`compute#instance_settings`) is retained in `status.observedState.kind`.
  - Updated resource docs link to `https://cloud.google.com/compute/docs/reference/rest/v1/instanceSettings`.
- **Judgement Queue Resolutions**:
  - Resolved all 7 entries for `ComputeInstanceSetting` in `apis/compute/judgement_queue.yaml`.
- **Verification**:
  - Generated CRDs and pruned types via `dev/tasks/generate-crds`.
  - Updated golden exceptions in `tests/apichecks/testdata/exceptions/alpha-missingfields.txt`.
  - Passed all unit tests in `apis/compute/...`, `pkg/controller/direct/compute/...`, `pkg/gcpurls/...`, and `tests/apichecks/...`.

### [2026-12-11] Greenfield Step 1b: Triage judgement queue and finalize direct KRM types and identity for ComputeSnapshotSetting
- **Context**: Triaged and finalized direct KRM types, identity, and references for `ComputeSnapshotSetting` (issue #17858) under `compute.cnrm.cloud.google.com/v1alpha1` following Greenfield Step 1b (`judgement/SKILL.md`).
- **Hierarchy & Parent Resolution**:
  - `SnapshotSettings` is a global singleton resource under `projects/{project}/global/snapshotSettings` in the Compute Engine v1 API.
  - Per `go/kcc-oneparent` and Case C of `PARENT_AND_IDENTITY.md` for singleton resources, retained `spec.projectRef` as required and removed `spec.location` and `spec.resourceID` since the resource is global and has a fixed URL in GCP without an arbitrary user-chosen resource ID.
  - Registered `//compute.googleapis.com/projects/{}/global/snapshotSettings` in `pkg/gcpurls/registry_test.go` `ignoredTemplates`.
- **Judgement Queue Resolutions**:
  - `untriaged-bulk-generation`: Resolved as `edited` after auditing proto vs KRM types, resolving docs link, removing location/resourceID, and verifying message map mapping.
  - `empty-observedstate`: Resolved as `edited`. Verified proto `SnapshotSettings` contains only configurable desired-state fields (`storage_location`) and no output-only fields; kept `ObservedState` commented out.
  - `verify-resource-docs-link`: Resolved as `edited`. Updated resource docs link to `https://cloud.google.com/compute/docs/reference/rest/v1/snapshotSettings` and removed guess marker.
  - `location-parent-unknown`: Resolved as `edited`. Removed `spec.location` as `ComputeSnapshotSetting` is a global singleton resource under `projects/{project}`.
  - `message-map-derived`: Resolved as `accepted`. Verified `Locations map[string]SnapshotSettingsStorageLocationSettingsStorageLocationPreference` maps cleanly with `mapper.generated.go`.
- **Verification**:
  - Re-ran `./apis/compute/generate.sh` and `dev/tasks/generate-crds`.
  - Re-recorded and confirmed `tests/apichecks/testdata/exceptions/alpha-missingfields.txt`.
  - Passed `TestComputeSnapshotSettingIdentity_Conformance`, `TestRegisteredTemplatesMatchCAI`, and all tests in `apis/compute/...`, `pkg/controller/direct/compute/...`, and `tests/apichecks/...`.

### [2026-12-11] Greenfield Step 1b: Triage judgement queue and finalize direct KRM types and identity for ComputePreviewFeature
- **Context**: Triaged and finalized direct KRM types, identity, and references for `ComputePreviewFeature` (issue #17833) under `compute.cnrm.cloud.google.com/v1alpha1` following Greenfield Step 1b (`judgement/SKILL.md`).
- **Hierarchy & Parent Resolution**:
  - `PreviewFeature` is a top-level global resource under `projects/{project}/global/previewFeatures/{previewFeature}`.
  - Per `PARENT_AND_IDENTITY.md` Case C (Global / Non-Locational), marked `spec.projectRef` as `// +required` and removed `spec.location`.
- **References & Structs**:
  - Moved `PreviewFeatureRolloutOperation` and `PreviewFeatureRolloutOperationRolloutInput` into `computepreviewfeature_types.go`.
  - Replaced string field `name` in `PreviewFeatureRolloutOperationRolloutInput` with `rolloutPlanRef *ComputeRolloutPlanRef` with `// +kcc:proto:field=google.cloud.compute.v1.PreviewFeatureRolloutOperationRolloutInput.name`.
  - Added handwritten mappers for `PreviewFeatureRolloutOperationRolloutInput` in `pkg/controller/direct/compute/computepreviewfeature_mapper.go` to cleanly map `rolloutPlanRef` to proto field `Name`.
  - Moved output-only fields `description` and `status` (`PreviewFeatureStatus`) from `ComputePreviewFeatureSpec` to `ComputePreviewFeatureObservedState` per proto comments.
- **Judgement Queue Resolutions**:
  - Resolved all 15 entries for `ComputePreviewFeature` in `apis/compute/judgement_queue.yaml` (`untriaged-bulk-generation`, `verify-resource-docs-link`, `location-parent-unknown`, `possible-reference-by-description`, `possible-status-field-in-spec`, `server-set-field-placed`, and `well-known-output-only-pattern-in-comment`).
  - Updated resource docs link to `https://cloud.google.com/compute/docs/reference/rest/v1/previewFeatures`.
- **Verification**:
  - Re-ran `./apis/compute/generate.sh` and `make resource-docs`.
  - Updated `tests/apichecks/testdata/exceptions/alpha-missingfields.txt`.
  - Ran `TestComputePreviewFeatureIdentity_Conformance`, `TestJudgementQueueIsWellFormed`, and all tests in `apis/compute/...`, `pkg/controller/direct/compute/...`, and `tests/apichecks/...`.

### [2026-12-11] Greenfield Step 1b: Triage judgement queue and finalize direct KRM types and identity for ComputeGlobalFrontendSetting
- **Context**: Triaged `apis/compute/judgement_queue.yaml` entries and finalized direct KRM types, IdentityV2, and reference types for `ComputeGlobalFrontendSetting` under `compute.cnrm.cloud.google.com/v1alpha1` (issue #17869) following Greenfield Step 1b (`judgement/SKILL.md`).
- **Hierarchy, Parent, & Identity**:
  - `GlobalFrontendSettings` is a project-level global singleton resource under `projects/{project}/global/globalFrontendSettings`.
  - Modeled hierarchy with required `spec.projectRef` (`// +required`) and removed `spec.location` as the resource is global (`location-parent-unknown`).
  - Removed `spec.resourceID` as the resource is a singleton with a fixed REST path and no server-side ID variable in the URL.
  - Conformance and identity resolution tests in `computeglobalfrontendsetting_identity_test.go` verify `FromExternal`, `ParentString`, `GetIdentity` (including status drift detection), and `Normalize`.
- **Fields & ObservedState**:
  - `description` was moved from `ComputeGlobalFrontendSettingSpec` to `ComputeGlobalFrontendSettingObservedState` per proto comment confirming it is output only (`well-known-output-only-pattern-in-comment`).
  - Accepted server-set output-only fields in `ObservedState` (`creationTimestamp`, `etag`, `id`, `kind`, `selfLink`).
- **Judgement Queue Resolutions**:
  - Resolved all 9 entries for `ComputeGlobalFrontendSetting` in `apis/compute/judgement_queue.yaml`.
  - Updated resource docs link to `https://cloud.google.com/compute/docs/reference/rest/v1/globalFrontendSettings` (`verify-resource-docs-link`).
- **Verification**:
  - Synchronized `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` via `TestCRDFieldPresenceInTestsForAlpha`.
  - Passed `TestRegisteredTemplatesMatchCAI`, `TestJudgementQueueIsWellFormed`, and all tests in `apis/compute/...` and `tests/apichecks/...`.

### [2026-12-11] Greenfield Step 1a: Prepopulate direct KRM types, identity, and judgement queue for ComputeGlobalFrontendSetting
- **Context**: Prepopulating direct KRM types, IdentityV2, reference, CRD, and `judgement_queue.yaml` for `ComputeGlobalFrontendSetting` under `compute.cnrm.cloud.google.com/v1alpha1` (issue #17811) following Greenfield Step 1a (`prepopulate/SKILL.md`).
- **Proto & Services**:
  - `GlobalFrontendSettings` represents project-level Global Frontend billing bundle settings in Compute Engine API v1 (`compute.googleapis.com`), accessed via `projects/{project}/global/globalFrontendSettings`.
  - Appended `GlobalFrontendSettings`, request messages (`GetGlobalFrontendSettingRequest`, `PatchGlobalFrontendSettingRequest`), and `GlobalFrontendSettingsService` to `dev/tools/controllerbuilder/generate-proto.sh`, following the established Compute v1 pattern (`WireGroup`, `CrossSiteNetwork`, `InstantSnapshotGroup`, `RolloutPlan`).
- **Prepopulation & Identity**:
  - Added dedicated `generate-types` with `--prepopulate-resource` and `--include-skipped-output`, and `generate-identity` with `--pattern ComputeGlobalFrontendSetting="projects/{project}/global/globalFrontendSettings"` to `apis/compute/generate.sh`.
  - Added `--skip-proto GlobalFrontendSettings` to `generate-mapper` in `apis/compute/generate.sh` as proto is managed via discovery/REST.
  - Generated `computeglobalfrontendsetting_types.go`, `computeglobalfrontendsetting_identity.generated.go`, `computeglobalfrontendsetting_reference.generated.go`, `computeglobalfrontendsetting_identity_generated_test.go`, and CRD manifest.
  - Added `ComputeGlobalFrontendSetting` to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
  - Kept review items in `apis/compute/judgement_queue.yaml` with status `open` for Step 1b triage.
- **Verification**:
  - Synchronized `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` via golden test runner.
  - Verified `apis/compute/generate.sh` idempotency.
  - Passed `TestComputeGlobalFrontendSettingIdentity_Conformance`, `TestRegisteredTemplatesMatchCAI`, all tests in `apis/compute/...`, `pkg/controller/direct/compute/...`, and `tests/apichecks/...`.

### [2026-12-10] Greenfield Step 2: Implement direct controller, E2E fixtures, and fuzzer for ComputeWireGroup
- **Context**: Implemented direct controller, round-trip fuzzer, and real-GCP recorded E2E fixtures for `ComputeWireGroup` (issue #17672) under `apis/compute/v1alpha1/` following Greenfield Step 2 (`generated/SKILL.md`).
- **Implementation & Controller Design**:
  - **Client & API**: `ComputeWireGroup` is a global resource under `projects/{project}/global/crossSiteNetworks/{crossSiteNetwork}/wireGroups/{wireGroup}` managed via `WireGroupsClient` using `compute.NewWireGroupsRESTClient(ctx, opts...)`. Added `newWireGroupsClient` to `pkg/controller/direct/compute/client.go`.
  - **Canonical Standards**:
    - `common.NormalizeGreenfieldReferences(ctx, reader, obj, nil)` called first in `AdapterForObject`.
    - `ComputeWireGroupIdentity` (`obj.GetIdentity`) used to extract `Project`, `CrossSiteNetwork`, and `WireGroup`.
    - `common.CompareGreenfieldSpec` with `structuredreporting.ReportDiff`.
    - Operation LROs handled via `op.Wait(ctx)` after `Insert`, `Patch`, and `Delete`.
    - `setStatus` updates `status.observedState` and `status.externalRef` on all reconciliation paths (including no-op update).
    - `Export` supported via `AdapterForURL` and `Export` method.
  - **Fuzzer**: Autogenerated `computewiregroup_fuzzer.generated.go` via `controllerbuilder generate-fuzzer --prepopulate-resource`. Verified 100% round-trip fidelity with `FOCUS=ComputeWireGroup go test -v ./pkg/fuzztesting/fuzztests -run TestFocusedMappers`.
  - **E2E Fixture Design & Dependencies**:
    - `ComputeWireGroup` is a child of `ComputeCrossSiteNetwork`. Minimal and maximal fixtures declare `ComputeCrossSiteNetwork` dependency in `dependencies.yaml`.
    - Real GCP requires `spec.wireProperties.bandwidthUnmetered` to be non-zero (e.g. 10 Gbps) even on minimal creation.
    - Minimal fixture verifies creation, update of `spec.description`, and deletion.
    - Maximal fixture exercises `spec.description`, `spec.adminEnabled`, and `spec.wireProperties` (`bandwidthAllocation`, `bandwidthUnmetered`, and `faultResponse`), mutating all fields in `update.yaml`.
    - Recorded both fixtures against real GCP (`RECORD_AUDIT_PROBE=1 ./hack/record-gcp`), passing all 7 automated lifecycle checks (V1-V7) including re-reconciliation testing.

### [2026-12-10] Greenfield Step 1b: Triage judgement queue and finalize direct KRM types and identity for ComputeWireGroup
- **Context**: Triaged and finalized direct KRM types, identity, and references for `ComputeWireGroup` (issue #17643) under `compute.cnrm.cloud.google.com/v1alpha1` following Greenfield Step 1b (`judgement/SKILL.md`).
- **Hierarchy & Parent Resolution**:
  - `WireGroup` is a child resource of Cross-Site Network (`crossSiteNetworks/{crossSiteNetwork}`) under `projects/{project}/global/crossSiteNetworks/{crossSiteNetwork}/wireGroups/{wireGroup}`.
  - Per `go/kcc-oneparent` and Case B of `PARENT_AND_IDENTITY.md`, modeled parent hierarchy as a single required, immutable `spec.parentRef *ComputeCrossSiteNetworkRef`, removing `spec.projectRef` and `spec.location`.
  - Re-running `generate.sh` updated `computewiregroup_identity.generated.go` to construct the identity and parse `spec.parentRef`, resolving `identity-root-unknown` and `location-parent-unknown`.
- **References & Structs**:
  - Moved `WireGroupEndpointInterconnect` to `computewiregroup_types.go`, replacing string field `interconnect` with `interconnectRef *ComputeInterconnectRef`.
  - Moved output-only fields `reconciling`, `topology`, and `wires` (and their nested structs) from `ComputeWireGroupSpec` to `ComputeWireGroupObservedState` per proto comments.
  - Marked `.spec.wires[].endpoints[].interconnect` as `not-applicable` in `judgement_queue.yaml` because `wires` is output-only and retained as raw string in `ObservedState`.
- **Judgement Queue Resolutions**:
  - Resolved all 24 entries in `apis/compute/judgement_queue.yaml` (untriaged-bulk-generation, identity-root-unknown, verify-resource-docs-link, message-map-derived, possible references, output-only fields, and server-set fields).
  - Updated resource docs link to `https://cloud.google.com/compute/docs/reference/rest/v1/wireGroups`.
- **Verification**:
  - Re-ran `./apis/compute/generate.sh` and `dev/tasks/generate-crds`.
  - Updated `tests/apichecks/testdata/exceptions/alpha-missingfields.txt`.
  - Passed `TestComputeWireGroupIdentity_Conformance`, `TestJudgementQueueIsWellFormed`, and all tests in `apis/compute/...`, `pkg/controller/direct/compute/...`, and `tests/apichecks/...`.

### [2026-12-10] Greenfield Step 2: Implement direct controller, fuzzer, and E2E fixtures for ComputeRoutePolicy
- **Context**: Implementing direct controller, fuzzer, and real-GCP recorded E2E fixtures for `ComputeRoutePolicy` (issue #17635) under `compute.cnrm.cloud.google.com/v1alpha1` following Greenfield Step 2 (`generated/SKILL.md`).
- **GCP API Details & Controller Design**:
  1. `RoutePolicy` in Compute Engine is child of Cloud Router, managed via `RoutersClient` (`gcp.NewRoutersRESTClient(ctx, opts...)`).
  2. Methods in API: `GetRoutePolicy`, `UpdateRoutePolicy`, `DeleteRoutePolicy`, `ListRoutePolicies`. Notice there is no separate `Create` method: `UpdateRoutePolicy` (`POST /projects/{project}/regions/{region}/routers/{router}/updateRoutePolicy`) is used by Compute Engine to create or update a route policy on a router.
  3. Non-404 Not Found Behavior: When a route policy does not exist, Compute Engine's `GetRoutePolicy` returns HTTP 400 Bad Request with message `Invalid value for field 'policy': '...'. The policy does not exist`. Added `isNotFound(err)` checking for both 404 and 400 with "does not exist", enabling `Find` to return `(false, nil)` and trigger `Create`.
  4. Optimistic Locking & Fingerprint: Handled `Fingerprint` on `Update`: copied `a.actual.Fingerprint` into `resource.Fingerprint` before calling `UpdateRoutePolicy`.
  5. Export Support: Implemented `AdapterForURL` and `Export` setting `obj.Spec.ParentRef = &computev1beta1.ComputeRouterRef{External: a.id.ParentString()}`. Added `ComputeRoutePolicy` to `tests/e2e/export.go`.
- **Fuzzer**: Autogenerated `computeroutepolicy_fuzzer.generated.go` via `controllerbuilder generate-fuzzer --prepopulate-resource`. Verified 100% round-trip fidelity with `FOCUS=ComputeRoutePolicy go test -v ./pkg/fuzztesting/fuzztests -run TestFocusedMappers`.
- **E2E Golden Testing**:
  - Authored minimal and maximal test fixtures with dependencies (`ComputeNetwork`, `ComputeRouter` with `asn: 64514`) under `pkg/test/resourcefixture/testdata/basic/compute/v1alpha1/computeroutepolicy/`.
  - Recorded golden HTTP traffic, audit probes, and exported objects against real GCP project `cnrm-barni-4` using `RECORD_AUDIT_PROBE=1 ./hack/record-gcp`.
  - Both minimal and maximal fixtures passed all 7 automated validation checks (V1-V7) with zero-diff steady-state re-reconciliation, clean deletion, and authentic Cloud Audit Log entries.

### [2026-12-10] Greenfield Step 1b: Triage judgement queue and finalize direct KRM types and identity for ComputeRoutePolicy
- **Context**: Triaged and finalized direct KRM types, identity, and references for `ComputeRoutePolicy` (issue #17580) under `compute.cnrm.cloud.google.com/v1alpha1` following Greenfield Step 1b (`judgement/SKILL.md`).
- **Hierarchy & Parent Resolution**:
  - `RoutePolicy` is a child resource of Cloud Router (`routers/{router}`) under `projects/{project}/regions/{region}/routers/{router}/routePolicies/{routePolicy}`.
  - Per `go/kcc-oneparent` and Case B of `PARENT_AND_IDENTITY.md`, modeled parent hierarchy as a single required, immutable `spec.parentRef *computev1beta1.ComputeRouterRef`, removing `spec.projectRef` and `spec.location`.
  - Re-running `generate.sh` updated `computeroutepolicy_identity.generated.go` to construct the identity and parse `spec.parentRef`, resolving `identity-root-unknown` and `location-parent-unknown`.
- **Judgement Queue Resolutions**:
  1. `untriaged-bulk-generation`: Resolved after triaging all findings; finalized parentRef, resource docs link, and verified empty observed state.
  2. `empty-observedstate`: Verified that `RoutePolicy` proto contains only user-configurable fields (`description`, `fingerprint`, `name`, `terms`, `type`) and no server-populated output-only fields; commented out `ObservedState` in Status.
  3. `identity-not-in-cai`: Verified template `//compute.googleapis.com/projects/{project}/regions/{region}/routers/{router}/routePolicies/{routePolicy}` against Compute Engine routers route policies REST URL path.
  4. `identity-root-unknown`: Modelled as `spec.parentRef (*computev1beta1.ComputeRouterRef)`.
  5. `verify-resource-docs-link`: Corrected resource documentation link to `https://cloud.google.com/compute/docs/reference/rest/v1/routers/getRoutePolicy`.
  6. `location-parent-unknown`: Removed `spec.location`; parent `ComputeRouter` names the region and project.
- **Verification**:
  - Re-ran `./apis/compute/generate.sh` and `dev/tasks/generate-crds`.
  - Updated `tests/apichecks/testdata/exceptions/alpha-missingfields.txt`.
  - Ran `tests/apichecks/...`, `pkg/gcpurls/...`, and `apis/compute/...` tests; all passed cleanly.

### [2026-12-10] Greenfield Step 1a: Prepopulate direct KRM types, identity, and judgement queue for ComputeRoutePolicy
- **Context**: Prepopulating direct KRM types, identity, reference, and `judgement_queue.yaml` for Greenfield resource `ComputeRoutePolicy` under `apis/compute/v1alpha1/` (issue #17540) following Greenfield Step 1a (`prepopulate/SKILL.md`).
- **Proto & Pattern**:
  - `RoutePolicy` is defined in Google Cloud Compute API v1 (`google/cloud/compute/v1/compute.proto`), and managed via the `Routers` service under `projects/{project}/regions/{region}/routers/{router}/routePolicies/{routePolicy}`.
  - Added dedicated `generate-types` with `--prepopulate-resource` and `--include-skipped-output`, and `generate-identity` with pattern `projects/{project}/regions/{region}/routers/{router}/routePolicies/{routePolicy}` to `apis/compute/generate.sh`.
- **Implementation & Verification**:
  1. Added `ComputeRoutePolicy` to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
  2. Executed `./apis/compute/generate.sh`, automatically generating `computeroutepolicy_types.go`, `computeroutepolicy_identity.generated.go`, `computeroutepolicy_reference.generated.go`, `computeroutepolicy_identity_generated_test.go`, CRD, and open triage entries in `apis/compute/judgement_queue.yaml`.
  3. Re-running `./apis/compute/generate.sh` confirmed zero diffs (idempotent).
  4. Updated `tests/apichecks/testdata/exceptions/alpha-missingfields.txt`.
  5. Tested package compilation (`go build ./apis/compute/... ./pkg/controller/direct/compute/...`), identity conformance tests (`TestComputeRoutePolicyIdentity_Conformance`), and API checks (`tests/apichecks/...`) with all checks passing cleanly.

### [2026-11-19] Greenfield Step 3: Implement MockGCP and Alignment for ComputeCompositeHealthCheck
- **Context**: Implemented MockGCP support and verified golden log alignment for `ComputeCompositeHealthCheck` (issue #16124) under `compute.cnrm.cloud.google.com/v1alpha1` following Greenfield Step 3 (`kcc-direct-mockgcp-implementer/SKILL.md`).
- **Mock Implementation & Alignment**:
  1. **Service Registration**: Registered `RegionCompositeHealthChecksServer` and `RegisterRegionCompositeHealthChecksHandler` in `mockgcp/mockcompute/service.go`.
  2. **Mock CRUD Handler**: Implemented `mockgcp/mockcompute/computecompositehealthchecks.go` supporting `Get`, `List`, `Insert`, `Patch`, and `Delete` for `RegionCompositeHealthChecksV1`.
     - Automatic expansion of relative paths for `healthDestination` and `healthSources` to canonical self-link URLs via `ExpandComputeLink(ctx, ...)`.
     - Generated numeric ID, creation timestamp, kind (`compute#compositeHealthCheck`), and regional self-link URLs.
     - Regional LRO operations started via `startRegionalLRO` for Insert (`compute.compositeHealthChecks.insert`), Patch (`compute.compositeHealthChecks.patch`), and Delete (`compute.compositeHealthChecks.delete`).
     - Fingerprint validation and computation via `computeFingerprint`.
  3. **Harness Allowlist**: Added `ComputeCompositeHealthCheck` to mock GCP supported GroupKinds in `config/tests/samples/create/harness.go`.
  4. **Golden Alignment & Presubmits**:
     - Generated `_http_mock.log` for both `computecompositehealthcheck-minimal` and `computecompositehealthcheck-maximal`.
     - Target resource CRUD traffic matched 100% with real GCP logs without requiring special normalization rules.
     - Verified `TestGoldenLogAlignment` passed with zero errors.
     - Verified `./dev/ci/presubmits/tests-e2e-fixtures-suite compute` passed all fixtures cleanly.

### [2026-11-19] Greenfield Step 1b: Triage judgement queue and finalize direct KRM types and identity for ComputePublicAdvertisedPrefix
- **Context**: Triaged and finalized direct KRM types, identity, and references for `ComputePublicAdvertisedPrefix` (issue #16083) following Greenfield Step 1b (`judgement/SKILL.md`).
- **Judgement Queue Resolutions & Learnings**:
  1. `untriaged-bulk-generation`: Resolved after triaging all fields, omissions, references, and KRM conventions.
  2. `verify-resource-docs-link`: Corrected resource documentation link to `https://cloud.google.com/compute/docs/reference/rest/v1/publicAdvertisedPrefixes`.
  3. `location-parent-unknown`: Verified `PublicAdvertisedPrefix` is a global resource under `projects/{project}/global/publicAdvertisedPrefixes/{publicAdvertisedPrefix}`, managed via `PublicAdvertisedPrefixes`. Removed `Location` from `ComputePublicAdvertisedPrefixSpec` and added `+required` to `ProjectRef`.
  4. `possible-reference-by-name` and `location-or-parent-ref` on `publicDelegatedPrefixs`: Proto comment notes that `public_delegated_prefixs` is `[Output Only]`. Moved `publicDelegatedPrefixs` from `ComputePublicAdvertisedPrefixSpec` to `ComputePublicAdvertisedPrefixObservedState`. References within output-only child prefix list are not in Spec.
  5. `possible-reference-by-name` and `well-known-output-only-pattern-in-comment` on `sharedSecret`: Proto comment explicitly marks `shared_secret` as `[Output Only] The shared secret to be used for reverse DNS verification.` It is not a reference to Secret Manager, but an output-only string generated by GCP. Moved from `Spec` to `ComputePublicAdvertisedPrefixObservedState`.
  6. `possible-status-field-in-spec` on `status`: Confirmed output-only operational status in GCP (e.g. INITIAL, VALIDATED, PREFIX_CONFIGURATION_COMPLETE); moved from `Spec` to `ComputePublicAdvertisedPrefixObservedState`.
  7. `well-known-output-only-pattern-in-comment` on `byoipAPIVersion`: Confirmed output-only; moved from `Spec` to `ComputePublicAdvertisedPrefixObservedState`.
  8. `possible-output-only-pattern-in-comment` on `pdpScope`: Proto comment notes `[output only]` specifically applies to the legacy `GLOBAL_AND_REGIONAL` enum value; the user specifies `REGIONAL` or `GLOBAL` upon creation. Kept as user-configurable desired state in `ComputePublicAdvertisedPrefixSpec`.
  9. `server-set-field-placed` on `creationTimestamp`, `id`, `kind`, and `selfLink`: Confirmed server-generated output-only fields; verified placement in `ComputePublicAdvertisedPrefixObservedState` and removed `+kcc:guess` comments.
- **Verification**:
  - Re-ran `./apis/compute/generate.sh` and verified CRD generation, mappers, deepcopy code.
  - Re-recorded and verified `tests/apichecks/testdata/exceptions/alpha-missingfields.txt`.
  - All unit tests (`apis/compute/...`), conformance identity tests, CAI template tests, and API checks (`tests/apichecks/...`) pass cleanly.

### [2026-11-18] Greenfield: Direct controller, fuzzer, and E2E fixtures for ComputeCompositeHealthCheck
- **Context**: Implemented direct controller, round-trip fuzzer, and real-GCP recorded E2E fixtures for `ComputeCompositeHealthCheck` (issue #16062) under `apis/compute/v1alpha1/` following Greenfield Step 2 (`generated/SKILL.md`).
- **Implementation & Controller Design**:
  1. **Client & API**: `ComputeCompositeHealthCheck` is a regional resource under `projects/{project}/regions/{region}/compositeHealthChecks/{compositehealthcheck}` managed via `RegionCompositeHealthChecksClient` with `gcp.NewRegionCompositeHealthChecksRESTClient(ctx, opts...)`.
  2. **Canonical Standards**:
     - `common.NormalizeGreenfieldReferences(ctx, reader, obj, nil)` called first in `AdapterForObject`.
     - `ComputeCompositeHealthCheckIdentity` (`obj.GetIdentity`) used to extract `Project`, `Region`, and `Compositehealthcheck`.
     - `common.CompareGreenfieldSpec` with `canonicalizeComputeURL` / `canonicalizeComputeURLs` normalization and `structuredreporting.ReportDiff`.
     - Fingerprint handling: In `Update`, `resource.Fingerprint = a.actual.Fingerprint` is populated for optimistic locking before invoking `Patch`.
     - Operation LROs handled via `op.Wait(ctx)` after `Insert`, `Patch`, and `Delete`.
     - `setStatus` updates `status.observedState` and `status.externalRef` on all reconciliation paths (including no-op update).
     - `Export` supported via `AdapterForURL` and `Export` method.
  3. **Fuzzer**: Autogenerated `computecompositehealthcheck_fuzzer.generated.go` via `controllerbuilder generate-fuzzer --prepopulate-resource`. Verified 100% round-trip fidelity with `FOCUS=ComputeCompositeHealthCheck go test -v ./pkg/fuzztesting/fuzztests -run TestFocusedMappers`.
  4. **E2E Fixture Design & Dependencies**:
     - `ComputeCompositeHealthCheck` requires `healthDestinationRef` (pointing to a regional ForwardingRule with `loadBalancingScheme: INTERNAL` or `INTERNAL_MANAGED`) and `healthSourceRefs` (pointing to one or more `ComputeHealthSource` resources in the same region).
     - To avoid network quota limits (`Quota 'NETWORKS' exceeded. Limit: 30.0 globally`), fixtures reference the pre-existing `default` VPC network and subnetwork externally (`projects/${projectId}/global/networks/default` and `projects/${projectId}/regions/us-central1/subnetworks/default`).
     - Minimal fixture creates a basic composite health check with 1 health source, and updates `spec.description`.
     - Maximal fixture exercises all fields (`resourceID`, `description`, `healthDestinationRef`, `healthSourceRefs`).
  5. **Real-GCP Golden Recording**:
     - Recorded golden HTTP logs and audit probes against project `cnrm-barni-4` using `RECORD_AUDIT_PROBE=1 ./hack/record-gcp`.
     - Both `computecompositehealthcheck-minimal` and `computecompositehealthcheck-maximal` achieved `PASS (7/7 checks passed)` on all lifecycle checks (V1–V7).

### [2026-11-18] Greenfield: Direct controller, fuzzer, and E2E fixtures for ComputeLicense
- **Context**: Implementing direct controller, fuzzer, and real-GCP recorded E2E fixtures for `ComputeLicense` under `compute.cnrm.cloud.google.com/v1alpha1` (issue #16046) following Greenfield Step 2 (`generated/SKILL.md`).
- **API & Controller Details**:
  - In Compute Engine API v1, licenses are global resources managed by `LicensesClient` (`gcp.NewLicensesRESTClient`).
  - Supported methods are `Insert` (POST `/projects/{project}/global/licenses`), `Get` (GET `/projects/{project}/global/licenses/{license}`), `Update` (PATCH `/projects/{project}/global/licenses/{license}` with `updateMask`), and `Delete` (DELETE `/projects/{project}/global/licenses/{license}`).
  - Valid mutable fields in `updateMask` on real GCP are `appendableToDisk` (`appendable_to_disk`), `removableFromDisk` (`removable_from_disk`), `minimumRetention` (`minimum_retention`), and `allowedReplacementLicenses` (`allowed_replacement_licenses`). Other fields like `description` are immutable once created.
  - The proto field `resource_requirements` (`LicenseResourceRequirements`) is deprecated and `[Input Only]`; GCP never returns it in `GET` responses, and it cannot be updated. Provided a `normalize` callback to `common.CompareGreenfieldSpec` to clear `ResourceRequirements = nil` during diff comparison, preventing false diffs.
- **Fuzzer**:
  - Autogenerated `computelicense_fuzzer.generated.go` via `controllerbuilder generate-fuzzer --prepopulate-resource`.
  - Added `f.Unimplemented_NotYetTriaged(".params")` for the unmapped input-only request parameter.
  - Verified 100% round-trip fidelity with `FOCUS=ComputeLicense go test -v ./pkg/fuzztesting/fuzztests -run TestFocusedMappers`.
- **E2E Golden Testing**:
  - Authored minimal and maximal test fixtures under `pkg/test/resourcefixture/testdata/basic/compute/v1alpha1/computelicense/`.
  - Recorded golden HTTP traffic and audit probes against real GCP project `cnrm-barni-4` using `RECORD_AUDIT_PROBE=1 ./hack/record-gcp`.
  - Both minimal and maximal fixtures passed all 7 automated lifecycle validation checks (V1-V7) with zero-diff steady-state re-reconciliation and clean deletion.

### [2026-11-18] Greenfield Step 1b: Triage judgement queue and finalize direct KRM types and identity for ComputeCompositeHealthCheck
- **Context**: Triaged and finalized direct KRM types, identity, and references for `ComputeCompositeHealthCheck` (issue #16042) following Greenfield Step 1b (`judgement/SKILL.md`).
- **Judgement Queue Resolutions & Learnings**:
  1. `untriaged-bulk-generation`: Resolved after triaging all fields, omissions, references, and KRM conventions.
  2. `verify-resource-docs-link`: Corrected resource documentation link to `https://cloud.google.com/compute/docs/reference/rest/v1/regionCompositeHealthChecks`.
  3. `location-parent-unknown`: Verified `CompositeHealthCheck` is a regional resource under `projects/{project}/regions/{region}/compositeHealthChecks/{compositehealthcheck}`, managed via `RegionCompositeHealthChecks`. Kept `spec.location` as a required string representing region matching Compute conventions (`ComputeHealthSource`, `ComputeHealthAggregationPolicy`).
  4. `location-or-parent-ref` and `well-known-output-only-pattern-in-comment` on `region`: The proto field `region` is an output-only URL string populated by GCP server. Removed `region` from `ComputeCompositeHealthCheckSpec` and placed in `ComputeCompositeHealthCheckObservedState.Region`.
  5. `possible-reference-by-sibling` on `.spec.healthSources`: Modeled as `HealthSourceRefs []ComputeHealthSourceRef` (`healthSourceRefs`), referencing sibling `ComputeHealthSource`.
  6. Unflagged reference on `.spec.healthDestination`: Proto documentation states that `health_destination` must be a URL pointing to a regional `ForwardingRule`. Converted to `HealthDestinationRef *computev1beta1.ForwardingRuleRef` (`healthDestinationRef`).
  7. `server-set-field-placed` on `creationTimestamp`, `id`, `kind`, `selfLink`, and `selfLinkWithID`: Confirmed server-generated output-only fields; verified placement in `ComputeCompositeHealthCheckObservedState` and removed `+kcc:guess` comments.
- **Verification**:
  - Re-ran `./apis/compute/generate.sh` and verified CRD generation, mappers, deepcopy code.
  - All unit tests (`apis/compute/...`), conformance identity tests, CAIS template tests, and API checks (`tests/apichecks/...`) pass cleanly.

### [2026-11-18] Greenfield: Triage judgement queue and finalize direct KRM types and identity for ComputeLicense
- **Triage Decisions**:
  - `untriaged-bulk-generation`: Resolved as `edited`.
  - `verify-resource-docs-link`: Resolved as `edited`. Updated resource docs link to `https://cloud.google.com/compute/docs/reference/rest/v1/licenses`.
  - `location-parent-unknown`: Resolved as `edited`. Removed `Location *string` from `ComputeLicenseSpec` and added `// +required` on `ProjectRef`, as `ComputeLicense` is a global resource parented by project (`projects/{project}/global/licenses/{license}`).
  - `well-known-output-only-pattern-in-comment` (`chargesUseFee`, `licenseCode`, `updateTimestamp`): Resolved as `edited`. Moved from `ComputeLicenseSpec` to `ComputeLicenseObservedState`.
  - `server-set-field-placed` (`creationTimestamp`, `id`, `kind`, `selfLink`, `selfLinkWithID`): Resolved as `accepted`. Removed `guess=placement` comments and confirmed they are server-set output-only fields in `ComputeLicenseObservedState`.
- **Regeneration & Verification**:
  - Ran `./apis/compute/generate.sh` to regenerate CRD, deepcopy functions, and mappers. Verified mapper in `pkg/controller/direct/compute/mapper.generated.go` correctly maps observedState and spec fields.
  - Re-recorded and verified `tests/apichecks/testdata/exceptions/alpha-missingfields.txt`.
  - Verified `apis/compute/generate.sh` idempotency (clean diff).
  - All tests passed: `TestComputeLicenseIdentity_Conformance`, `pkg/gcpurls`, `tests/apichecks/...`, `apis/compute/...`, and `pkg/controller/direct/compute/...`.

### [2026-11-18] Greenfield: Prepopulate direct KRM types, identity, and judgement queue for ComputeLicense
- **Context**: Prepopulating direct KRM types, identity, reference, and `judgement_queue.yaml` for Greenfield resource `ComputeLicense` under `apis/compute/v1alpha1/` (issue #16016).
- **Proto & Pattern**:
  - `License` is defined in Google Cloud Compute API v1 (`google/cloud/compute/v1/compute.proto`), and managed via the `Licenses` service (`projects/{project}/global/licenses/{license}`).
  - Added dedicated `generate-types` with `--prepopulate-resource` and `--include-skipped-output`, and `generate-identity` with pattern `projects/{project}/global/licenses/{license}` to `apis/compute/generate.sh`.
- **Implementation & Verification**:
  1. Added `ComputeLicense` to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
  2. Executed `./apis/compute/generate.sh`, automatically generating `computelicense_types.go`, `computelicense_identity.generated.go`, `computelicense_reference.generated.go`, `computelicense_identity_generated_test.go`, CRD, and open triage entries in `apis/compute/judgement_queue.yaml`.
  3. Re-running `./apis/compute/generate.sh` confirmed zero diffs (idempotent).
  4. Updated `tests/apichecks/testdata/exceptions/alpha-missingfields.txt`.
  5. Tested package compilation (`go build ./apis/compute/... ./pkg/controller/direct/compute/...`), identity conformance tests (`TestComputeLicenseIdentity_Conformance`), URL registry tests (`go test ./pkg/gcpurls/...`), and API checks (`tests/apichecks/...`) with all checks passing cleanly.

### [2026-11-17] MockGCP Implementation and Alignment for ComputeInstantSnapshotGroup
- **Context**: Implementing MockGCP service and log alignment for `ComputeInstantSnapshotGroup` (issue #15890) following Greenfield Step 3 & Step 4 (`.gemini/skills/kcc-direct-mockgcp-implementer/SKILL.md`).
- **Findings & Implementation**:
  1. **Direct computepb HTTP Mux Routing**: Similar to `computevmextensionpolicies.go`, `InstantSnapshotGroup` services are served directly via `mux.HandlePath` using `cloud.google.com/go/compute/apiv1/computepb` types and `*pb.Operation` LROs for both zonal (`InstantSnapshotGroupsV1`) and regional (`RegionInstantSnapshotGroupsV1`) scopes.
  2. **Field Population & Operations**:
     - `Insert` populates `Id`, `Kind`, `CreationTimestamp`, `SelfLink`, `SelfLinkWithId`, `Status: READY`, and scope link (`Zone` or `Region`).
     - `SourceConsistencyGroup` is canonicalized to full self link URL, and `ResourceStatus` is populated with `ConsistencyMembershipResolutionTime` and `SourceInfo` (`ConsistencyGroup` URL and `ConsistencyGroupId` policy ID).
     - Standard zonal/regional LRO operations are started via `startZonalLRO` / `startRegionalLRO` setting `TargetId` and `TargetLink`, enabling automatic placeholder replacement (`${instantSnapshotGroupID}`).
  3. **Normalization & Alignment**:
     - Normalized `consistencyMembershipResolutionTime` in `mockgcp/mockcompute/normalize.go` and `tests/e2e/normalize.go` (`replacePaths`).
     - Ignored `consistencyMembershipResolutionTime` during JSON comparison in `pkg/test/resourcefixture/golden_alignment_test.go` (`normalizeRepresentation`).
  4. **Verification**:
     - Removed skip by allowlisting `ComputeInstantSnapshotGroup` in `config/tests/samples/create/harness.go`.
     - Regenerated `_http_mock.log` and updated golden object files using `./hack/compare-mock`.
     - Verified `TestGoldenLogAlignment` and `TestRealHTTPLogsDoNotContainMockGCP` pass cleanly with zero errors.
     - Presubmit `./dev/ci/presubmits/tests-e2e-fixtures-suite compute` passed all 204 tests in parallel.

### [2026-11-16] Greenfield Controller, Fuzzer, and E2E Fixtures for ComputeInstantSnapshotGroup
- **Context**: Implementing direct controller, fuzzer, and real-GCP recorded E2E fixtures for `ComputeInstantSnapshotGroup` (issue #15866) following Greenfield Step 2 (`generated/SKILL.md`).
- **Findings & Implementation**:
  1. **Dual Zonal & Regional Client Support**: `InstantSnapshotGroups` in Compute Engine are supported in both zonal (`compute.InstantSnapshotGroupsClient`) and regional (`compute.RegionInstantSnapshotGroupsClient`) scopes. Added `newInstantSnapshotGroupsClient` and `newRegionInstantSnapshotGroupsClient` in `pkg/controller/direct/compute/client.go`.
  2. **Controller Logic**: Implemented `InstantSnapshotGroupAdapter` satisfying all 5 canonical Greenfield controller standards:
     - REST client options configured via `m.config.RESTClientOptions()`.
     - `common.NormalizeGreenfieldReferences(ctx, reader, obj, nil)` called first in `AdapterForObject`.
     - `ComputeInstantSnapshotGroupIdentity` (`obj.GetIdentity`) used to obtain `project`, `location` (zone or region), and `instantsnapshotgroup` name.
     - `common.CompareGreenfieldSpec` with `structuredreporting.ReportDiff` for change detection in `Update`.
     - Awaiting Compute Engine operations LROs via `op.Wait(ctx)` after `Insert` and `Delete`.
     - `setStatus` called on all reconciliation paths, including no-op updates.
  3. **Immutability & URL Trimming**: Instant snapshot groups are immutable in Compute Engine (only `insert`, `get`, `delete`, `list`, `setIamPolicy`, `testIamPermissions` exist; no `patch` or `update` method). In `Update`, `CompareGreenfieldSpec` detects diffs and reports an error if modified. In `normalize`, `canonicalizeComputeURL` trims the URL prefix for `sourceConsistencyGroup` to prevent false diffs during re-reconciliation against GCP responses returning the full URI.
  4. **Consistency Group Dependency**: Real GCP enforces that an instant snapshot group cannot be created on an empty consistency group (`Cannot take an instant snapshot group on an empty consistency group`). Test fixtures therefore define both a `ComputeResourcePolicy` (with `diskConsistencyGroupPolicy.enabled: true`) and a `ComputeDisk` referencing that policy in `dependencies.yaml`.
  5. **Fuzzer**: Autogenerated `computeinstantsnapshotgroup_fuzzer.generated.go` via `controllerbuilder generate-fuzzer --prepopulate-resource`. Verified 100% round-trip fidelity with `FOCUS=ComputeInstantSnapshotGroup go test -v ./pkg/fuzztesting/fuzztests -run TestFocusedMappers`.
  6. **E2E Golden Testing**: Authored minimal and maximal test fixtures under `pkg/test/resourcefixture/testdata/basic/compute/v1alpha1/computeinstantsnapshotgroup/`. Recorded golden HTTP traffic and audit probes against real GCP project `cnrm-barni-4` using `RECORD_AUDIT_PROBE=1 ./hack/record-gcp`. Both minimal and maximal fixtures passed all 7 automated lifecycle validation checks (V1-V7) with zero-diff steady-state re-reconciliation and clean deletion.
  7. **CRD Field Coverage**: Verified `WRITE_GOLDEN_OUTPUT=1 go test -v ./tests/apichecks/... -run TestCRDFieldPresenceInTestsForAlpha` passes with all spec fields covered.

### [2026-06-20] Direct Migration of ComputeSecurityPolicy
- **Context**: Implementing the direct controller and test fixtures for `ComputeSecurityPolicy` (issue #10602).
- **Problem**: `ComputeSecurityPolicy` has distinct clients for global vs. regional resources, namely `SecurityPoliciesClient` and `RegionSecurityPoliciesClient`. Both are needed to fully support both global and regional KCC resource configurations without separate controllers.
- **Solution**: Evaluated the resource identity to dynamically detect if `Region` is specified. If `Region` is non-empty, we instantiate and invoke regional client methods (e.g., `InsertRegionSecurityPolicyRequest`, `PatchRegionSecurityPolicyRequest`, `DeleteRegionSecurityPolicyRequest`, and regional `Get`), otherwise we default to the global client methods. Copied GCP fingerprint metadata back to desired model in `Update` to avoid any modification conflicts.
- **Impact**: Highly modular, unified adapter pattern that completely avoids duplicating reconcilers for global and regional variants of Compute API resources.

### [2026-06-23] Direct Migration of ComputeAutoscaler
- **Context**: Implementing the direct controller and test fixtures for `ComputeAutoscaler` (issue #10727).
- **Problem**: `ComputeAutoscaler` has a target reference (`TargetRef`) referring to `ComputeInstanceGroupManager`, which is a legacy DCL-reconciled resource. Since MockGCP does not support mocking the DCL-managed `InstanceGroupManagers` API, any `ComputeAutoscaler` E2E tests containing this dependency will be skipped on MockGCP.
- **Solution**: We implemented the direct controller for `ComputeAutoscaler` and registered `k8s.ReconcilerTypeDirect` in `static_config.go` under `SupportedControllers`. To support resolving the referenced resource, we wrote a helper `resolveComputeAutoscalerRefs` to dynamically fetch the status fields (`status.externalRef` or `status.selfLink`) of the referenced `ComputeInstanceGroupManager`. We verified mappers and fuzzer correctness by running targeted fuzz roundtrip tests with `FOCUS=ComputeAutoscaler`.
- **Impact**: Dynamic testing ensures the direct controller is automatically vetted, and any mappers or fuzzers are fully verified, even if real API dependencies prevent executing the full E2E test against MockGCP.

### [2026-06-28] Direct Migration of ComputeTargetHTTPSProxy and MockGCP Fixes
- **Context**: Implementing the direct controller and test fixtures for `ComputeTargetHTTPSProxy` (issue #10925).
- **Problem**: Ran into two MockGCP bugs:
  1. `CertificateManagerCertificates` references in the direct controller are mapped with `//certificatemanager.googleapis.com/` prefix, which was not handled by mock compute `globalTargetHttpsProxies` / `regionalTargetHttpsProxies` (they only trimmed `https://certificatemanager.googleapis.com/v1/`).
  2. `sslCertificates` references parsed by `parseGlobalSslCertificateName` and `parseRegionalSslCertificateName` assumed a relative URL with exactly 5 or 6 tokens, and failed with `sslCertName <nil> is not valid` when absolute compute URLs were passed by the direct controller.
- **Solution**:
  1. Updated the mock `globaltargethttpsproxiesv1.go` and `regionaltargethttpsproxiesv1.go` to support both `https://` and `//` prefixes when parsing certificate manager certificate strings.
  2. Added trimming of standard absolute compute URL prefixes to `parseGlobalSslCertificateName` and `parseRegionalSslCertificateName` inside MockGCP compute SSL certificate services, ensuring relative and absolute URL formats are parsed seamlessly.
- **Impact**: Ensures complete compatibility and seamless alignment between direct controllers and MockGCP/legacy controllers for SSL certificates and Certificate Manager integrations.

### [2026-06-29] Direct Migration of ComputeNodeTemplate
- **Context**: Implementing the direct controller and test fixtures for `ComputeNodeTemplate` (issue #10951).
- **Problem**: `ComputeNodeTemplate` is completely immutable in GCP (cannot be updated after creation). In direct reconciliation, if a resource cannot be updated, we must still detect diffs and return an error.
- **Solution**: Implemented the direct controller under `pkg/controller/direct/compute/` and supported client options using `newNodeTemplatesClient` in `client.go`. In the adapter's `Update` method, we perform standard `compareComputeNodeTemplate` comparison on spec fields. If a diff is found, we surface the diff back to the user via `structuredreporting.ReportDiff` and return a descriptive error stating that the resource is immutable.
- **Impact**: Ensures strict correctness and immutability compliance while surfacing exact diffs and errors dynamically on the resource status. Tests passed successfully against MockGCP.

### [2026-06-29] Direct Migration of ComputeInstanceGroupManager
- **Context**: Implementing the direct controller and test fixtures for `ComputeInstanceGroupManager` (issue #10958).
- **Problem**: `ComputeInstanceGroupManager` can be zonal or regional, meaning both `InstanceGroupManagersClient` and `RegionInstanceGroupManagersClient` are required. Furthermore, GCP returns full URLs for references (e.g., `InstanceTemplate`, `HealthCheck`, zones in `DistributionPolicy`), whereas users may specify relative names, causing false diffs.
- **Solution**:
  1. Added zonal and regional REST client instantiations under `pkg/controller/direct/compute/client.go`.
  2. Implemented `ComputeInstanceGroupManagerAdapter` routing requests to zonal/regional clients depending on the location of the resource.
  3. Pre-normalized all URL fields (e.g., `InstanceTemplate`, `HealthCheck`, `TargetPools`, and zone names) to relative paths using `refs.TrimComputeURIPrefix` and `lastComponent` before diff comparison.
  4. Duplicated `regionalcomputeinstancegroupmanager` and `zonalcomputeinstancegroupmanager` to `-direct` variants with direct-reconciler annotations, successfully recorded golden files and HTTP traffic against MockGCP, and passed the full presubmit suites.
- **Impact**: Clean package-isolated direct controller supporting both zonal and regional instance group managers while completely avoiding any drift loops or false diffs.

### [2026-10-15] Direct Migration of ComputeProjectMetadata
- **Context**: Implementing direct controller and test fixtures for `ComputeProjectMetadata` (issue #13992).
- **Implementation**:
  1. Added `newProjectsClient` to `gcpClient` under `pkg/controller/direct/compute/client.go` using GAPIC REST client `compute.NewProjectsRESTClient`.
  2. Implemented `ComputeProjectMetadataAdapter` under `pkg/controller/direct/compute/computeprojectmetadata_controller.go`, supporting `Find`, `Create`, `Update`, `Delete`, and `Export`.
  3. Registered dual controllers in `pkg/controller/resourceconfig/static_config.go` with `SupportedControllers: [Direct, Terraform]` keeping default as `Terraform` for brownfield backward compatibility.
  4. Executed `hack/compare-mock` and verified E2E test scenarios for direct reconciliation, legacy fallback, and `TestMigrationToDirect`.
- **Impact**: Successfully enables direct reconciliation for `ComputeProjectMetadata` with 0 diffs during takeover and steady-state re-reconciliation.

### [2026-10-30] Direct Migration of ComputeManagedSSLCertificate
- **Context**: Implementing direct controller and test fixtures for `ComputeManagedSSLCertificate` (issue #14697).
- **Problem**: In GCP, SSL certificates are immutable and cannot be updated after creation. The legacy controller had server defaults (`type: "MANAGED"`, `name`) and status fields that needed clean handling during brownfield takeover without drift loops or diff mismatches.
- **Solution**:
  1. Added `newSslCertificatesClient` in `pkg/controller/direct/compute/client.go` using GAPIC REST client (`compute.NewSslCertificatesRESTClient`).
  2. Implemented `ComputeManagedSSLCertificateAdapter` supporting `Find`, `Create`, `Update`, `Delete`, and `Export`.
  3. In `Update`, used `common.CompareBrownfieldSpec` to automatically adopt server-defaulted fields (`type: "MANAGED"`, `name`) via its `MergeUnsetFields` step, reporting diffs via `structuredreporting.ReportDiff` and returning an error explaining immutability if diffs exist.
  4. Registered dual controllers in `pkg/controller/resourceconfig/static_config.go` with `SupportedControllers: [Direct, Terraform]` while keeping `DefaultController` as legacy `Terraform`.
  5. Validated against real GCP and MockGCP with recorded test fixtures and golden comparisons.
- **Impact**: Provides a robust, idiomatic direct controller for `ComputeManagedSSLCertificate` with zero-write re-reconciliation and clean immutability enforcement.

### [2026-11-10] Greenfield: Prepopulate types, identity, and judgement queue for ComputeCrossSiteNetwork
- **Context**: Greenfield implementation of `ComputeCrossSiteNetwork` (issue #15355).
- **Proto & Service**: `CrossSiteNetwork` is a GA resource under Google Cloud Compute Engine v1 (and present in `cloud.google.com/go/compute/apiv1/computepb`), but was not present in the pinned googleapis SHA in `.build/third_party/googleapis`. Following the existing pattern in `dev/tools/controllerbuilder/generate-proto.sh` (e.g. `SecurityPolicyAssociation`), we patched `google/cloud/compute/v1/compute.proto` to include `CrossSiteNetwork` message and service definitions, keeping the pinned commit intact.
- **Prepopulation**: Ran `generate-types --prepopulate-resource` and `generate-identity` with pattern `projects/{project}/global/crossSiteNetworks/{crossSiteNetwork}`.
- **Release Bundle**: Added `ComputeCrossSiteNetwork` to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
- **Validation**: Added entry to `alpha-missingfields.txt` via golden test runner. All tests in `apis/compute/...`, `tests/apichecks/...`, and `dev/tasks/build-release-bundle` passed cleanly.

### [2026-11-11] Greenfield Prepopulate of ComputeInstantSnapshot
- **Context**: Prepopulating direct KRM types, identity, and judgement queue for Greenfield resource `ComputeInstantSnapshot` (issue #15354).
- **Problem**: When configuring `apis/compute/generate.sh`, passing `--prepopulate-resource` to the existing multi-resource `generate-types` command enabled `--emit-message-maps`, causing `AutoscalingPolicy` to be un-commented in `apis/compute/v1alpha1/types.generated.go`. This triggered a compilation conflict in `mapper.generated.go` because a handwritten `FixedOrPercent_v1alpha1_FromProto` had a mismatched return type.
- **Solution**:
  1. Kept the existing multi-resource `generate-types` invocation untouched without `--prepopulate-resource`.
  2. Added a separate, dedicated `generate-types` invocation with `--prepopulate-resource` and `generate-identity` strictly for `ComputeInstantSnapshot`.
  3. Added `--prepopulate-resource` to `generate-mapper` (alongside `--multiversion`), which correctly emits inline message map conversions without compiler collisions.
  4. Added `ComputeInstantSnapshot` to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
  5. Added non-idiomatic proto comment exception to `tests/apichecks/testdata/exceptions/comments.txt` and updated `tests/apichecks/testdata/exceptions/alpha-missingfields.txt`.
- **Impact**: Complies with Greenfield Step 1 review standards by enabling `--prepopulate-resource` on `generate-mapper` while safely isolating `--prepopulate-resource` in `generate-types` for newly scaffolded resources in shared services.

### [2026-11-11] Greenfield Judgement Queue Triage for ComputeInstantSnapshot
- **Context**: Triaging `judgement_queue.yaml` and finalizing direct KRM types, identity, and references for `ComputeInstantSnapshot` (issue #15378).
- **Findings**:
  1. `ComputeInstantSnapshot` can be created either for a zonal disk or a regional disk. In GCP CAIS, it has two name formats: `//compute.googleapis.com/projects/{project}/zones/{zone}/instantSnapshots/{name}` and `//compute.googleapis.com/projects/{project}/regions/{region}/instantSnapshots/{name}`.
  2. Because `controllerbuilder generate-identity` only generates a single template pattern and cannot express dual zonal and regional templates for a resource, `ComputeInstantSnapshotIdentity` was promoted to handwritten `computeinstantsnapshot_identity.go`, mirroring `ComputeDisk` (`ZonalComputeInstantSnapshotIdentityFormat` and `RegionalComputeInstantSnapshotIdentityFormat`).
  3. `SourceDisk` is a reference to a `ComputeDisk` and was converted to `SourceDiskRef *computev1beta1.ComputeDiskRef` with `json:"sourceDiskRef,omitempty"` and `// +kcc:proto:field=google.cloud.compute.v1.InstantSnapshot.source_disk`.
  4. Top-level `Labels` and output-only fields (`architecture`, `diskSizeGB`, `labelFingerprint`, `region`, `resourceStatus`, `satisfiesPzi`, `satisfiesPzs`, `sourceDiskID`, `status`, `zone`) were moved to `ComputeInstantSnapshotObservedState` or omitted from Spec.
  5. In `apis/compute/generate.sh`, removed the isolated prepopulation block and added `ComputeInstantSnapshot:InstantSnapshot` to the main `generate-types` invocation without `--prepopulate-resource`.
- **Impact**: Cleanly resolved all 24 entries in `apis/compute/judgement_queue.yaml`. All unit tests, CAIS golden tests, and API checks pass.

### [2026-11-11] Greenfield Controller, Fuzzer, and E2E Fixtures for ComputeInstantSnapshot
- **Context**: Implementing the direct controller, fuzzer, and real-GCP recorded E2E fixtures for `ComputeInstantSnapshot` (issue #15386).
- **Findings**:
  1. `InstantSnapshots` in Compute Engine are regional or zonal and require separate clients: `compute.InstantSnapshotsClient` and `compute.RegionInstantSnapshotsClient`. Added `newInstantSnapshotsClient` and `newRegionInstantSnapshotsClient` in `pkg/controller/direct/compute/client.go`.
  2. Instant snapshots in GCP are immutable (no update or patch method exists on the client). In `Update`, `common.CompareGreenfieldSpec` checks for changes and returns a clear error if modified.
  3. When `SourceDisk` is returned from GCP `Get`, it has the full URL format (`https://www.googleapis.com/...`), while `SourceDiskRef` on KRM objects or resolved by `NormalizeGreenfieldReferences` uses the relative format (`projects/...`). A normalization hook was supplied to `CompareGreenfieldSpec` to strip the compute URL prefix, preventing false diffs during re-reconciliation.
  4. Fuzzer round-trip testing (`FOCUS=ComputeInstantSnapshot`) required marking unmapped proto fields (`.params`, `.source_instant_snapshot_group`, `.source_instant_snapshot_group_id`) as `f.Unimplemented_NotYetTriaged`.
  5. Minimal and maximal fixtures were created and recorded against real GCP with `RECORD_AUDIT_PROBE=1 ./hack/record-gcp`. Both minimal and maximal fixtures passed all 7 automated validation checks.
- **Impact**: Clean direct controller and fuzzer implementation for `ComputeInstantSnapshot` verified end-to-end against real GCP.

### [2026-11-11] MockGCP Implementation and Alignment for ComputeInstantSnapshot
- **Context**: Implementing MockGCP service handlers and aligning mock golden logs with authentic real GCP traffic for `ComputeInstantSnapshot` (issue #15421).
- **Implementation**:
  1. Implemented `InstantSnapshotsV1` (zonal) and `RegionInstantSnapshotsV1` (regional) in `mockgcp/mockcompute/instantsnapshotsv1.go`, handling Get, Insert, Delete, and SetLabels.
  2. Registered both gRPC servers and HTTP mux handlers in `mockgcp/mockcompute/service.go`.
  3. Added `ComputeInstantSnapshot` to supported GroupKinds for MockGCP testing in `config/tests/samples/create/harness.go`.
  4. Updated empty labels fingerprint in `mockgcp/mockcompute/utils.go` to return standard Compute Engine constant `42WmSpB8rSM=` when no labels are specified.
  5. Populated `SatisfiesPzi: true` on instant snapshots to match real GCP behavior observed in KRM status objects.
  6. Automatically populated source disk metadata (`SourceDiskId`, `DiskSizeGb`) from mock storage when available, defaulting to standard 10GB pd size.
  7. Ran `hack/compare-mock` and verified 0 diff in golden objects, generated `_http_mock.log` files, and verified clean pass of `TestGoldenLogAlignment` and `./dev/ci/presubmits/tests-e2e-fixtures-suite compute`.
- **Impact**: Provides hermetic MockGCP simulation for both zonal and regional instant snapshots with zero diff against authentic real GCP golden logs.

### [2026-11-11] Greenfield Prepopulate of ComputeVMExtensionPolicy
- **Context**: Prepopulating direct KRM types, IdentityV2, reference, and `judgement_queue.yaml` for `ComputeVMExtensionPolicy` under `apis/compute/v1alpha1/` (issue #15353).
- **Proto & Service Details**: `VmExtensionPolicy` and `ZoneVmExtensionPolicies` service exist in `cloud.google.com/go/compute/apiv1/computepb` and newer googleapis revisions, but are missing from the pinned googleapis commit (1765b559c4). Following the established pattern for Compute (e.g. `SecurityPolicyAssociation`), patched `dev/tools/controllerbuilder/generate-proto.sh` to inject `VmExtensionPolicy` and `ZoneVmExtensionPolicies` into `google/cloud/compute/v1/compute.proto`.
- **Implementation**:
  1. Configured `apis/compute/generate.sh` with `generate-types` (including `ComputeVMExtensionPolicy`), `generate-identity`, and `--prepopulate-resource` on `generate-mapper`, and added manual mapper helpers in `pkg/controller/direct/compute/computevmextensionpolicy_mapper.go` for `ExtensionPolicies` map conversion.
  2. Registered `ComputeVMExtensionPolicy` in `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
  3. Generated types, CRD, and `apis/compute/judgement_queue.yaml` with open triage findings.
  4. Verified conformance tests and updated golden exceptions in `tests/apichecks/testdata/exceptions/alpha-missingfields.txt`.

### [2026-11-11] Greenfield Judgement Queue Triage for ComputeVMExtensionPolicy
- **Context**: Triaging `judgement_queue.yaml` and finalizing direct KRM types, identity, and references for `ComputeVMExtensionPolicy` (issue #15399).
- **Findings & Resolutions**:
  1. **Pattern & Service Hierarchy**: `ComputeVMExtensionPolicy` is managed via the `ZoneVmExtensionPolicies` REST API under `projects/{project}/zones/{zone}/vmExtensionPolicies/{vmextensionpolicy}`. Locked in this pattern in `apis/compute/generate.sh` via `--pattern ComputeVMExtensionPolicy=projects/{project}/zones/{zone}/vmExtensionPolicies/{vmextensionpolicy}` and resolved `identity-multi-pattern`.
  2. **Location**: Retained `spec.location` as a required string representing the zone name (`location-parent-unknown`), matching Compute conventions (e.g. `ComputeInstantSnapshot`).
  3. **Documentation**: Updated `+kcc:source:resource-docs=` to `https://cloud.google.com/compute/docs/reference/rest/v1/zoneVmExtensionPolicies` and removed `// +kcc:guess=source-link reason=verify-resource-docs-link`, resolving `verify-resource-docs-link`.
  4. **Output-Only Fields**: `globalResourceLink`, `managedByGlobal`, `state`, and `updateTimestamp` were identified as output-only per proto comments and moved from `ComputeVMExtensionPolicySpec` to `ComputeVMExtensionPolicyObservedState`. Removed resolved `// +kcc:guess=placement` comments.
  5. Custom Mappers: Implemented `ComputeVMExtensionPolicySpec_v1alpha1_FromProto` and `ComputeVMExtensionPolicySpec_v1alpha1_ToProto` in `pkg/controller/direct/compute/computevmextensionpolicy_mapper.go` so `generate-mapper` avoids attempting to map the moved output-only fields to Spec.
  6. Testing: Added unit tests in `computevmextensionpolicy_identity_test.go` covering `FromExternal`, `ParentString`, `GetIdentity` (including status drift detection), and `ComputeVMExtensionPolicyRef.ValidateExternal`/`Normalize`. Updated `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` for the removed Spec fields.

### [2026-11-13] Greenfield Prepopulate of ComputeGlobalVMExtensionPolicy
- **Context**: Prepopulating direct KRM types, IdentityV2, reference, and `judgement_queue.yaml` for `ComputeGlobalVMExtensionPolicy` under `apis/compute/v1alpha1/` (issue #15534).
- **Proto & Service Details**: `GlobalVmExtensionPolicy` and `GlobalVmExtensionPolicies` service exist in the Compute v1 Discovery document (`projects/{project}/global/vmExtensionPolicies/{globalVmExtensionPolicy}`), but were missing from the pinned googleapis commit (1765b559c4). Following the established pattern for Compute (e.g. `SecurityPolicyAssociation`, `VmExtensionPolicy`), patched `dev/tools/controllerbuilder/generate-proto.sh` to inject `GlobalVmExtensionPolicy` messages and `GlobalVmExtensionPolicies` service into `google/cloud/compute/v1/compute.proto`.
- **Implementation**:
  1. Added `GlobalVmExtensionPolicy` definitions to `dev/tools/controllerbuilder/generate-proto.sh`.
  2. Registered `ComputeGlobalVMExtensionPolicy` in `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
  3. Configured `apis/compute/generate.sh` with dedicated `generate-types --prepopulate-resource` and `generate-identity` for `ComputeGlobalVMExtensionPolicy:GlobalVmExtensionPolicy`.
  4. Added `--skip-proto` for `GlobalVmExtensionPolicy` messages to `generate-mapper` in `apis/compute/generate.sh` to prevent undefined symbol compilation errors against the currently pinned `cloud.google.com/go/compute` client library version (`v1.63.0`) which has not yet exposed Go SDK types for global VM extension policies.
  5. Scaffolded `apis/compute/v1alpha1/computeglobalvmextensionpolicy_types.go`, generated identity, reference, deepcopy, CRD, and `judgement_queue.yaml` with open triage findings.
  6. Verified compilation of `apis/compute/...` and `pkg/controller/direct/compute/...`, conformance tests, and updated golden exceptions in `tests/apichecks/testdata/exceptions/alpha-missingfields.txt`.

### [2026-11-13] Greenfield Judgement Queue Triage for ComputeGlobalVMExtensionPolicy
- **Context**: Triaged `judgement_queue.yaml` and finalized direct KRM types, identity, and references for `ComputeGlobalVMExtensionPolicy` (issue #15558).
- **Findings & Resolutions**:
  1. **Pattern & Service Hierarchy**: `ComputeGlobalVMExtensionPolicy` is managed via the `GlobalVmExtensionPolicies` REST API under `projects/{project}/global/vmExtensionPolicies/{globalvmextensionpolicy}`. Locked in this pattern in `apis/compute/generate.sh` via `--pattern ComputeGlobalVMExtensionPolicy=projects/{project}/global/vmExtensionPolicies/{globalvmextensionpolicy}` and resolved `identity-multi-pattern`.
  2. **Location**: Removed `spec.location` because `ComputeGlobalVMExtensionPolicy` is global and has no location/region/zone segment (`location-parent-unknown`). Made `spec.projectRef` required with `// +required`.
  3. **Documentation**: Updated `+kcc:source:resource-docs=` to `https://cloud.google.com/compute/docs/reference/rest/v1/globalVmExtensionPolicies` and removed `// +kcc:guess=source-link reason=verify-resource-docs-link`, resolving `verify-resource-docs-link`.
  4. **Output-Only Fields & RolloutOperation Structs**:
     - `scopedResourceStatus` and `updateTimestamp` were identified as output-only per proto comments and moved from `ComputeGlobalVMExtensionPolicySpec` to `ComputeGlobalVMExtensionPolicyObservedState`.
     - `GlobalVmExtensionPolicyRolloutOperation` was split into desired state (`GlobalVMExtensionPolicyRolloutOperation` containing only user-configurable `rolloutInput`) and observed state (`GlobalVMExtensionPolicyRolloutOperationObservedState` containing output-only `rolloutStatus`).
     - Moved `GlobalVMExtensionPolicyRolloutOperation*` structs to `computeglobalvmextensionpolicy_types.go` to preserve `map[string]...` in `LocationRolloutStatus` without requiring repo-wide `--emit-message-maps`.
  5. **Triage Queue**: Resolved all 27 entries for `ComputeGlobalVMExtensionPolicy` in `apis/compute/judgement_queue.yaml`.
  6. **Testing**: Added unit tests in `computeglobalvmextensionpolicy_identity_test.go` covering `FromExternal`, `ParentString`, `GetIdentity` (including status drift detection), and `ComputeGlobalVMExtensionPolicyRef.ValidateExternal`/`Normalize`. Updated `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` for the removed Spec fields.

### [2026-11-12] Greenfield: Prepopulate direct KRM types, identity, and judgement queue for ComputeHealthAggregationPolicy
- **Context**: Prepopulating direct KRM types, identity, and judgement queue for `ComputeHealthAggregationPolicy` (issue #15466).
- **Proto & Service**:
  - `HealthAggregationPolicy` is defined in Google Cloud Compute API v1 (`google/cloud/compute/v1/compute.proto`), and managed via the `RegionHealthAggregationPolicies` service (`projects/{project}/regions/{region}/healthAggregationPolicies/{healthAggregationPolicy}`).
  - Pinned `apis/git.versions` (`1765b559c4`) predates the inclusion of `HealthAggregationPolicy` in `compute.proto` (which was merged upstream in revision 20261026). Similar to `SecurityPolicyAssociation`, patched `dev/tools/controllerbuilder/generate-proto.sh` to include `HealthAggregationPolicy` and `RegionHealthAggregationPolicies` during proto compilation.
- **Scaffolding**:
  - Ran `generate-types` with `--prepopulate-resource` for `ComputeHealthAggregationPolicy:HealthAggregationPolicy` and `generate-identity`.
  - Added `ComputeHealthAggregationPolicy` to `apis/compute/generate.sh` and added to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
  - Regenerated CRDs and updated test exception for alpha missing fields (`tests/apichecks/testdata/exceptions/alpha-missingfields.txt`).
- **Verification**:
  - All unit tests (`apis/compute/...`), conformance identity tests, and API checks (`tests/apichecks/...`) pass cleanly.

### [2026-11-12] Greenfield: Triage judgement queue and finalize direct KRM types and identity for ComputeHealthAggregationPolicy
- **Context**: Triaged and finalized direct KRM types, identity, and references for `ComputeHealthAggregationPolicy` (issue #15482) following Greenfield Step 1b (`judgement/SKILL.md`).
- **Judgement Queue Resolutions & Learnings**:
  1. `untriaged-bulk-generation`: Accepted after validating fields, conventions, references, and omissions.
  2. `verify-resource-docs-link`: Corrected resource documentation URL to `https://cloud.google.com/compute/docs/reference/rest/v1/regionHealthAggregationPolicies`.
  3. `location-parent-unknown`: Verified `HealthAggregationPolicy` is a regional resource located under `projects/{project}/regions/{region}/healthAggregationPolicies/{healthAggregationPolicy}`. Kept `spec.location` as a required string representing the region, matching Compute service conventions (`ComputeNetworkAttachment`, `ComputeHealthAggregationPolicy`).
  4. `location-or-parent-ref` for `spec.region`: The proto field `region` is an output-only URL string populated by GCP server. Removed `spec.region` and moved to `status.observedState.region`.
  5. `server-set-field-placed` for `creationTimestamp`, `id`, `kind`, `selfLink`, and `selfLinkWithId`: Confirmed server-generated output-only fields; verified their placement under `status.observedState`.
  6. Incorporated `ComputeHealthAggregationPolicy:HealthAggregationPolicy` into the primary `generate-types` and `generate-identity` commands in `apis/compute/generate.sh`.
  7. Regenerated types, CRDs, mappers, deepcopy code, and updated `alpha-missingfields.txt`.
- **Verification**:
  - All unit tests (`apis/compute/...`), conformance identity tests, and API checks (`tests/apichecks/...`) pass cleanly.

### [2026-11-13] Greenfield Controller, Fuzzer, and E2E Fixtures for ComputeVMExtensionPolicy
- **Context**: Implementing direct controller, fuzzer, and real-GCP recorded E2E fixtures for `ComputeVMExtensionPolicy` (issue #15517).
- **Findings & Implementation**:
  1. **Client**: Utilized GAPIC REST client `gcp.NewZoneVmExtensionPoliciesRESTClient(ctx, opts...)` matching the `ZoneVmExtensionPolicies` service in GCP Compute Engine API v1.
  2. **Controller Logic**: Implemented `VmExtensionPolicyAdapter` satisfying all 5 canonical Greenfield controller standards:
     - REST client options configured via `m.config.RESTClientOptions()`.
     - `common.NormalizeGreenfieldReferences(ctx, reader, obj, nil)` called first in `AdapterForObject`.
     - `ComputeVMExtensionPolicyIdentity` (`obj.GetIdentity`) used to obtain `project`, `zone`, and `vmextensionpolicy` name.
     - `common.CompareGreenfieldSpec` with `structuredreporting.ReportDiff` for change detection in `Update`.
     - `setStatus` called on all reconciliation paths, including no-op updates.
  3. **RPC Lifecycle**: Handled `Insert` (POST), `Get` (GET), `Update` (PATCH), and `Delete` (DELETE) operations, awaiting the resulting Compute `ZoneOperations` LROs via `op.Wait(ctx)`.
  4. **Fuzzer**: Autogenerated `computevmextensionpolicy_fuzzer.generated.go` via `controllerbuilder generate-fuzzer --prepopulate-resource`. Verified round-trip fidelity with `FOCUS=ComputeVMExtensionPolicy go test ./pkg/fuzztesting/fuzztests -run TestFocusedMappers`.
  5. **E2E Golden Testing**: Authored minimal and maximal test fixtures with valid versions (`2.57.0` and `2.58.0`) and configurations for `ops-agent`. Successfully executed and recorded golden HTTP traffic against real GCP (`RECORD_AUDIT_PROBE=1 ./hack/record-gcp`), verifying V1-V7 validation checks, zero-diff re-reconciliation, and clean deletion.

### [2026-11-13] MockGCP Implementation and Alignment for ComputeVMExtensionPolicy
- **Context**: Implementing MockGCP service handlers and aligning mock golden logs with authentic real GCP traffic for `ComputeVMExtensionPolicy` (issue #15556).
- **Findings & Implementation**:
  1. **Mock Service**: Implemented `ZoneVmExtensionPoliciesV1` in `mockgcp/mockcompute/computevmextensionpolicies.go`, handling `Get`, `Insert`, `Update`, and `Delete` requests using the GAPIC computepb types (`cloud.google.com/go/compute/apiv1/computepb`), backing them with mock storage and zonal LROs (`startZonalLRO`).
  2. **HTTP Routing**: Registered routes (`GET`, `POST`, `PATCH`, `DELETE`) for `/compute/v1/projects/{project}/zones/{zone}/vmExtensionPolicies` in `mockgcp/mockcompute/service.go` using `runtime.ForwardResponseMessage` to ensure correct HTTP response header and payload formatting.
  3. **Harness Support**: Added `ComputeVMExtensionPolicy` to the mock supported kinds in `config/tests/samples/create/harness.go`.
  4. **Normalization**: Configured normalization in `mockgcp/mockcompute/normalize.go` and `tests/e2e/normalize.go` for `updateTimestamp` (`mockgcpregistry.PlaceholderTimestamp` / `mockgcpregistry.PlaceholderTime`) matching server timestamps.
  5. **Validation**: Ran `hack/compare-mock` for minimal and maximal fixtures; both passed with zero diff in golden objects and mock HTTP logs (`_http_mock.log`), and verified `./dev/ci/presubmits/tests-e2e-fixtures-suite compute` succeeded.

### [2026-11-13] Greenfield Direct Controller, Fuzzer, and E2E Fixtures for ComputeCrossSiteNetwork
- **Context**: Implementing direct controller, fuzzer, and real-GCP recorded E2E fixtures for `ComputeCrossSiteNetwork` (issue #15591).
- **Controller Implementation**:
  1. Added `newCrossSiteNetworksClient` in `pkg/controller/direct/compute/client.go` using GAPIC REST client (`compute.NewCrossSiteNetworksRESTClient`).
  2. Implemented `CrossSiteNetworkAdapter` in `pkg/controller/direct/compute/computecrosssitenetwork_controller.go` adhering to the Greenfield direct controller standards: GAPIC REST client, `common.NormalizeGreenfieldReferences`, `IdentityV2`, `common.CompareGreenfieldSpec` with `structuredreporting.ReportDiff`, post-LRO `get`, and `setStatus`.
  3. Registered model in `static_config.go` with `generate_static_config.py`.
- **Fuzzer**:
  1. Generated deterministic round-trip fuzzer `computecrosssitenetwork_fuzzer.generated.go`. Verified with `FOCUS=ComputeCrossSiteNetwork go test -v ./pkg/fuzztesting/fuzztests -run TestFocusedMappers`.
- **E2E Golden Fixtures**:
  1. Created minimal and maximal fixtures under `pkg/test/resourcefixture/testdata/basic/compute/v1alpha1/computecrosssitenetwork/`.
  2. Recorded golden HTTP logs and object states against real GCP via `RECORD_AUDIT_PROBE=1 ./hack/record-gcp`. Both minimal and maximal fixtures passed all 7 automated lifecycle validation checks.

### [2026-11-14] MockGCP Implementation and Alignment for ComputeCrossSiteNetwork
- **Context**: Implementing MockGCP service handlers and aligning mock golden logs with authentic real GCP traffic for `ComputeCrossSiteNetwork` (issue #15622).
- **Findings & Implementation**:
  1. **Mock Service**: Implemented `crossSiteNetworks` in `mockgcp/mockcompute/computecrosssitenetworks.go`, handling `Get`, `Insert`, `Patch`, `Delete`, and `List` requests using the generated protobuf types (`mockgcp/generated/mockgcp/cloud/compute/v1`), backed by mock storage and global LROs (`startGlobalLRO`).
  2. **Registration**: Registered `CrossSiteNetworksServer` on gRPC server and registered HTTP handler with `RegisterCrossSiteNetworksHandler` in `mockgcp/mockcompute/service.go`.
  3. **Harness Support**: Added `ComputeCrossSiteNetwork` to the supported mock GCP resources in `config/tests/samples/create/harness.go`.
  4. **Log Alignment**: Existing compute normalizers in `mockgcp/mockcompute/normalize.go` automatically match `${crossSiteNetworkID}` via `targetLink` placeholder parsing.
  5. **Validation**: Ran `hack/compare-mock` for minimal and maximal fixtures; both passed with zero discrepancies in mock HTTP logs (`_http_mock.log`) and golden files. Verified `TestGoldenLogAlignment/compute/v1alpha1/computecrosssitenetwork` passes with zero errors.

### [2026-11-13] Greenfield Prepopulate of ComputeInterconnectGroup
- **Context**: Prepopulating direct KRM types, IdentityV2, reference, and `judgement_queue.yaml` for Greenfield resource `ComputeInterconnectGroup` under `apis/compute/v1alpha1/` (issue #15613).
- **Proto & Service Details**: `InterconnectGroup` is defined in Google Cloud Compute API v1 (`google/cloud/compute/v1/compute.proto`), and managed via the `InterconnectGroups` service (`projects/{project}/global/interconnectGroups/{interconnectgroup}`).
- **Implementation**:
  1. Configured `apis/compute/generate.sh` with `generate-types` (adding `ComputeInterconnectGroup:InterconnectGroup` with `--prepopulate-resource`) and `generate-identity`.
  2. Executed `./apis/compute/generate.sh`, automatically generating `computeinterconnectgroup_types.go`, `computeinterconnectgroup_identity.generated.go`, `computeinterconnectgroup_reference.generated.go`, `computeinterconnectgroup_identity_generated_test.go`, and CRD manifests.
  3. Added `ComputeInterconnectGroup` to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
  4. Added `computeinterconnectgroups.compute.cnrm.cloud.google.com` entries to `tests/apichecks/testdata/exceptions/alpha-missingfields.txt`.
  5. Recorded review items in `apis/compute/judgement_queue.yaml` with `status: open` for Step 1b triage.
- **Verification**:
  - All unit tests (`apis/compute/...`), conformance identity tests, and API checks (`tests/apichecks/...`) pass cleanly.

### [2026-11-14] Greenfield: Triage judgement queue and finalize direct KRM types and identity for ComputeInterconnectGroup
- **Context**: Triaged and finalized direct KRM types, identity, and references for `ComputeInterconnectGroup` (issue #15621) following Greenfield Step 1b (`judgement/SKILL.md`).
- **Judgement Queue Resolutions & Learnings**:
  1. `untriaged-bulk-generation`: Resolved after triaging all fields, omissions, references, and KRM conventions.
  2. `verify-resource-docs-link`: Corrected resource documentation link to `https://cloud.google.com/compute/docs/reference/rest/v1/interconnectGroups`.
  3. `location-parent-unknown`: Verified `InterconnectGroup` is a global resource parented by project (`projects/{project}/global/interconnectGroups/{interconnectgroup}`). Removed `spec.location` and kept `spec.projectRef` (`// +required`).
  4. `possible-reference-by-sibling` on `.spec.interconnects.KEY.interconnect`: Converted to `InterconnectRef *ComputeInterconnectRef` in `InterconnectGroupInterconnect` (moved to `computeinterconnectgroup_types.go`). `generate-mapper` generates conversion to/from proto string field.
  5. `message-map-derived` on `.spec.interconnects`: Accepted; accurately models proto `map<string, InterconnectGroupInterconnect>`.
  6. `well-known-output-only-pattern-in-comment` on `configured` and `physicalStructure`: Proto comments mark `InterconnectGroupConfigured` and `InterconnectGroupPhysicalStructure` as output-only. Moved `Configured *InterconnectGroupConfigured` and `PhysicalStructure *InterconnectGroupPhysicalStructure` from `ComputeInterconnectGroupSpec` to `ComputeInterconnectGroupObservedState`. Marked corresponding `possible-reference-by-sibling` and `location-or-parent-ref` on their nested fields as `not-applicable` because status fields do not use KRM references.
  7. `server-set-field-placed` on `creationTimestamp`, `etag`, `id`, `kind`, and `selfLink`: Confirmed server-generated output-only fields; verified placement in `ComputeInterconnectGroupObservedState` and removed `+kcc:guess` comments.
- **Verification**:
  - Re-ran `./apis/compute/generate.sh` and verified CRD generation, mappers, deepcopy code.
  - All unit tests (`apis/compute/...`), conformance identity tests, and API checks (`tests/apichecks/...`) pass cleanly.

### [2026-11-13] Greenfield Controller, Fuzzer, and E2E Fixtures for ComputeHealthAggregationPolicy
- **Context**: Implementing direct controller, fuzzer, and real-GCP recorded E2E fixtures for `ComputeHealthAggregationPolicy` (issue #15601) following Greenfield Step 2 (`generated/SKILL.md`).
- **Findings & Implementation**:
  1. **Client**: GAPIC REST client `gcp.NewRegionHealthAggregationPoliciesRESTClient(ctx, opts...)` matches the `RegionHealthAggregationPolicies` service in GCP Compute Engine API v1. Because Compute Engine APIs do not follow standard AIP method and service naming (`Insert` vs `Create`, `Patch` vs `Update`, `RegionHealthAggregationPolicies` vs `HealthAggregationPolicies`), `controllerbuilder generate-controller` required adjusting the client and RPC calls (`Insert`, `Get`, `Patch`, `Delete`).
  2. **Controller Logic**: Implemented `HealthAggregationPolicyAdapter` satisfying all 5 canonical Greenfield controller standards:
     - REST client options configured via `m.config.RESTClientOptions()`.
     - `common.NormalizeGreenfieldReferences(ctx, reader, obj, nil)` called first in `AdapterForObject`.
     - `ComputeHealthAggregationPolicyIdentity` (`obj.GetIdentity`) used to obtain `project`, `region`, and `healthaggregationpolicy` name.
     - `common.CompareGreenfieldSpec` with `structuredreporting.ReportDiff` for change detection in `Update`.
     - Fingerprint handling: In `Update`, preserved `resource.Fingerprint = a.actual.Fingerprint` required by Compute Engine optimistic locking.
     - `setStatus` called on all reconciliation paths, including no-op updates.
  3. **RPC Lifecycle**: Handled `Insert` (POST), `Get` (GET), `Patch` (PATCH), and `Delete` (DELETE) operations, awaiting the resulting Compute regional operations LROs via `op.Wait(ctx)`.
  4. **Fuzzer**: Autogenerated `computehealthaggregationpolicy_fuzzer.generated.go` via `controllerbuilder generate-fuzzer --prepopulate-resource`. Verified round-trip fidelity with `FOCUS=ComputeHealthAggregationPolicy go test ./pkg/fuzztesting/fuzztests -run TestFocusedMappers`.
  5. **E2E Golden Testing**: Authored minimal and maximal test fixtures with `policyType: BACKEND_SERVICE_POLICY`, mutating `description`, `minHealthyThreshold`, and `healthyPercentThreshold` in `update.yaml`. Successfully executed and recorded golden HTTP traffic against real GCP (`RECORD_AUDIT_PROBE=1 ./hack/record-gcp`), verifying V1-V7 validation checks, zero-diff re-reconciliation, and clean deletion.

### [2026-11-14] MockGCP Implementation and Alignment for ComputeHealthAggregationPolicy
- **Context**: Implementing MockGCP service handlers and aligning mock golden logs with authentic real GCP traffic for `ComputeHealthAggregationPolicy` (issue #15628) following Greenfield Step 3 (`kcc-direct-mockgcp-implementer/SKILL.md`).
- **Findings & Implementation**:
  1. **Mock Service**: Implemented `RegionHealthAggregationPoliciesV1` in `mockgcp/mockcompute/computehealthaggregationpolicies.go`, handling `Get`, `Insert`, `Patch`, and `Delete` requests using the generated protobuf types (`pb.HealthAggregationPolicy`), backing them with mock storage and regional LROs (`startRegionalLRO`).
  2. **Defaults & Fingerprint**:
     - Populated default values on insert: `healthyPercentThreshold` defaults to 60, `minHealthyThreshold` defaults to 1.
     - Generated `Fingerprint` using `computeFingerprint(obj)` on insert and patch, validating optimistic locking match on patch requests when provided.
     - Formatted operation types matching GCP Compute Engine behavior: `compute.regionHealthAggregationPolicies.insert`, `compute.healthAggregationPolicies.patch`, `compute.regionHealthAggregationPolicies.delete`.
  3. **Registration & Harness**:
     - Registered `pb.RegisterRegionHealthAggregationPoliciesServer` and `pb.RegisterRegionHealthAggregationPoliciesHandler` in `mockgcp/mockcompute/service.go`.
     - Added `ComputeHealthAggregationPolicy` to supported mock GroupKinds in `config/tests/samples/create/harness.go`.
  4. **Validation**:
     - Verified `tests/e2e/ratcheting.go` allows re-reconciliation testing for `ComputeHealthAggregationPolicy`.
     - Ran `hack/compare-mock` for minimal and maximal fixtures; both passed with zero diff in golden objects and mock HTTP logs (`_http_mock.log`).
     - Ran `pkg/test/resourcefixture` alignment test suite (`TestGoldenLogAlignment`) with 0 errors.
     - Ran `./dev/ci/presubmits/tests-e2e-fixtures-suite compute` with all 192 tests passing.
     - Ran `scripts/validate-prereqs.sh` with all formatting, code generation, and manifest validations passing.

### [2026-11-14] Greenfield Step 1a: Prepopulate ComputeStoragePool
- **Context**: Prepopulating direct KRM types, IdentityV2, reference, CRD, and `judgement_queue.yaml` for `ComputeStoragePool` (issue #15640).
- **Findings & Implementation**:
  1. **Proto & Pattern**: Compute StoragePool message is in `google.cloud.compute.v1` (`StoragePool`). Due to compute proto RPC HTTP bindings lacking `{name=...}` assignment patterns, `--pattern ComputeStoragePool=projects/{project}/zones/{zone}/storagePools/{storagePool}` was provided to `generate-identity` in `apis/compute/generate.sh` to resolve pattern ambiguity.
  2. **Generation**: Added `--prepopulate-resource` block for `ComputeStoragePool:StoragePool` and `generate-identity` in `apis/compute/generate.sh`. Ran script to generate KRM types (`computestoragepool_types.go`), IdentityV2 (`computestoragepool_identity.generated.go`), reference (`computestoragepool_reference.generated.go`), CRD (`apiextensions.k8s.io_v1_customresourcedefinition_computestoragepools.compute.cnrm.cloud.google.com.yaml`), and mapper stubs.
  3. **Release Bundle & Apichecks**: Added `ComputeStoragePool` to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`. Updated `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` via `WRITE_GOLDEN_OUTPUT=1 go test ./tests/apichecks/...`.
  4. **Validation**: Verified `apis/compute/generate.sh` idempotency, `TestComputeStoragePoolIdentity_Conformance`, apichecks, cais tests, and full package builds with zero errors.

### [2026-11-14] Greenfield Step 1b: Triage judgement queue and finalize direct KRM types and identity for ComputeStoragePool
- **Context**: Triaged and finalized direct KRM types, identity, and references for `ComputeStoragePool` (issue #15652) following Greenfield Step 1b (`judgement/SKILL.md`).
- **Judgement Queue Resolutions & Learnings**:
  1. `untriaged-bulk-generation`: Resolved after triaging all spec and status fields, omissions, docs link, output-only fields, and KRM conventions.
  2. `verify-resource-docs-link`: Verified and updated `+kcc:source:resource-docs` link to `https://cloud.google.com/compute/docs/reference/rest/v1/storagePools`.
  3. `location-parent-unknown`: Verified `StoragePool` is a zonal resource parented by project and zone (`projects/{project}/zones/{zone}/storagePools/{storagePool}`). Kept `spec.projectRef` (`*refsv1beta1.ProjectRef` with `// +required`) and `spec.location` (`string` with `// +required`, representing the zone name) matching Compute conventions.
  4. `location-or-parent-ref` and `well-known-output-only-pattern-in-comment` on `zone`: In the proto, `StoragePool.zone` is explicitly output-only (`[Output Only] URL of the zone where the storage pool resides...`). Removed `zone` from Spec and moved to `ComputeStoragePoolObservedState.zone`; zone location on creation is specified via `spec.location`.
  5. `possible-status-field-in-spec` and `well-known-output-only-pattern-in-comment` on `state`, `status`, and `resource_status`: Proto comments mark `state`, `status`, and `resource_status` (and all nested fields in `StoragePoolResourceStatus`) as output-only. Moved them from `ComputeStoragePoolSpec` to `ComputeStoragePoolObservedState`.
  6. Top-level `labels` and `label_fingerprint`: Removed top-level `labels` from `ComputeStoragePoolSpec` (reconciled via `metadata.labels`); moved `label_fingerprint` to `ComputeStoragePoolObservedState`.
  7. `server-set-field-placed` on `creationTimestamp`, `id`, `kind`, `selfLink`, and `selfLinkWithID`: Confirmed output-only server-set fields and removed guess markers.
  8. Implemented unit tests in `computestoragepool_identity_test.go` covering identity parsing, parent string formatting, spec identity resolution, and drift detection.
- **Verification**:
  - Re-ran `./apis/compute/generate.sh` and verified CRD generation, mappers, deepcopy code.
  - Re-recorded `tests/apichecks/testdata/exceptions/alpha-missingfields.txt`.
  - All unit tests (`apis/compute/...`), conformance identity tests, and API checks (`tests/apichecks/...`) pass cleanly.
### [2026-11-14] Greenfield Prepopulate of ComputeInterconnectAttachmentGroup
- **Context**: Prepopulating direct KRM types, IdentityV2, reference, and `judgement_queue.yaml` for Greenfield resource `ComputeInterconnectAttachmentGroup` under `apis/compute/v1alpha1/` (issue #15656).
- **Proto & Service Details**: `InterconnectAttachmentGroup` is defined in Google Cloud Compute API v1 (`google/cloud/compute/v1/compute.proto`), and managed via the `InterconnectAttachmentGroups` service (`projects/{project}/global/interconnectAttachmentGroups/{interconnectattachmentgroup}`).
- **Implementation**:
  1. Added allowlist URL exception to `pkg/gcpurls/registry_test.go` for `//compute.googleapis.com/projects/{}/global/interconnectAttachmentGroups/{}`.
  2. Added `ComputeInterconnectAttachmentGroup:InterconnectAttachmentGroup` to `generate-types` and `generate-identity` in `apis/compute/generate.sh`.
  3. Added `ComputeInterconnectAttachmentGroup` to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
  4. Executed `./apis/compute/generate.sh`, automatically generating `computeinterconnectattachmentgroup_types.go`, `computeinterconnectattachmentgroup_identity.generated.go`, `computeinterconnectattachmentgroup_reference.generated.go`, `computeinterconnectattachmentgroup_identity_generated_test.go`, and CRD manifests.
  5. Updated `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` with entries for `computeinterconnectattachmentgroups.compute.cnrm.cloud.google.com`.
  6. Kept all entries in `apis/compute/judgement_queue.yaml` with `status: open` for Step 1b triage.
- **Verification**:
  - All unit tests (`apis/compute/...`), conformance identity tests, and API checks (`tests/apichecks/...`) pass cleanly.

### [2026-11-14] Greenfield: Triage judgement queue and finalize direct KRM types and identity for ComputeInterconnectAttachmentGroup
- **Context**: Triaged and finalized direct KRM types, identity, and references for `ComputeInterconnectAttachmentGroup` (issue #15665) following Greenfield Step 1b (`judgement/SKILL.md`).
- **Judgement Queue Resolutions & Learnings**:
  1. `untriaged-bulk-generation`: Resolved after triaging all fields, omissions, references, and KRM conventions.
  2. `verify-resource-docs-link`: Corrected resource documentation link to `https://cloud.google.com/compute/docs/reference/rest/v1/interconnectAttachmentGroups`.
  3. `location-parent-unknown`: Verified `InterconnectAttachmentGroup` is a global resource parented by project (`projects/{project}/global/interconnectAttachmentGroups/{interconnectattachmentgroup}`). Removed `spec.location` and kept `spec.projectRef` (`// +required`).
  4. `possible-reference-by-sibling` on `.spec.interconnectGroup`: Converted to `InterconnectGroupRef *ComputeInterconnectGroupRef` in `ComputeInterconnectAttachmentGroupSpec`. `generate-mapper` automatically maps to/from proto string field.
  5. `message-map-derived` on `.spec.attachments`: Accepted; accurately models proto `map<string, InterconnectAttachmentGroupAttachment>`. Moved `InterconnectAttachmentGroupAttachment` to `computeinterconnectattachmentgroup_types.go` and converted `attachment` to `AttachmentRef *computev1beta1.ComputeInterconnectAttachmentRef`. `generate-mapper` automatically generates bidirectional conversion between `*computev1beta1.ComputeInterconnectAttachmentRef` and proto string field `attachment`.
  6. `well-known-output-only-pattern-in-comment` on `configured` and `logicalStructure`: Proto comments mark `InterconnectAttachmentGroupConfigured` and `InterconnectAttachmentGroupLogicalStructure` as output-only. Moved `Configured *InterconnectAttachmentGroupConfigured` and `LogicalStructure *InterconnectAttachmentGroupLogicalStructure` from `ComputeInterconnectAttachmentGroupSpec` to `ComputeInterconnectAttachmentGroupObservedState`. Marked corresponding `location-or-parent-ref` on nested fields as `not-applicable` because status fields do not use KRM references.
  7. `server-set-field-placed` on `creationTimestamp`, `etag`, `id`, `kind`, and `selfLink`: Confirmed server-generated output-only fields; verified placement in `ComputeInterconnectAttachmentGroupObservedState` and removed `+kcc:guess` comments.
- **Verification**:
  - Re-ran `./apis/compute/generate.sh` and verified CRD generation, mappers, deepcopy code.
  - Updated `tests/apichecks/testdata/exceptions/alpha-missingfields.txt`.
  - All unit tests (`apis/compute/...`), conformance identity tests, and API checks (`tests/apichecks/...`) pass cleanly.

### [2026-11-14] Greenfield: Direct Controller, Fuzzer, and E2E Fixtures for ComputeInterconnectGroup
- **Context**: Implementing direct controller, round-trip fuzzer, and authentic E2E test fixtures for Greenfield resource `ComputeInterconnectGroup` under `compute.cnrm.cloud.google.com/v1alpha1` (issue #15644).
- **Controller & Fuzzer Implementation**:
  1. Generated initial scaffolding via `controllerbuilder generate-controller` and `controllerbuilder generate-fuzzer --prepopulate-resource`.
  2. Implemented `InterconnectGroupAdapter` using GAPIC REST client `gcp.NewInterconnectGroupsRESTClient(ctx, opts...)` from `cloud.google.com/go/compute/apiv1`.
  3. Integrated Greenfield standards:
     - `common.NormalizeGreenfieldReferences(ctx, reader, obj, nil)` called first in `AdapterForObject`.
     - `ComputeInterconnectGroupIdentity` (`obj.GetIdentity`) used to obtain `project` and `interconnectgroup` name.
     - `common.CompareGreenfieldSpec` with `structuredreporting.ReportDiff` for change detection in `Update`.
     - Formatted `UpdateMask` as comma-separated string (`strings.Join(updateMask.Paths, ",")`) matching Compute Engine API conventions.
     - Awaiting Compute Engine global operations LROs via `op.Wait(ctx)` after `Insert`, `Patch`, and `Delete`.
     - `setStatus` called on all reconciliation paths, including no-op updates.
  4. Autogenerated `computeinterconnectgroup_fuzzer.generated.go`. Verified 100% round-trip fidelity with `FOCUS=ComputeInterconnectGroup go test -v ./pkg/fuzztesting/fuzztests -run TestFocusedMappers`.
- **E2E Golden Testing**:
  1. Authored `computeinterconnectgroup-minimal` and `computeinterconnectgroup-maximal` fixtures exercising `create.yaml` and `update.yaml` (`NO_SLA` -> `PRODUCTION_NON_CRITICAL` and updating `description`).
  2. Recorded authentic golden logs against real GCP project `cnrm-barni-4` using `RECORD_AUDIT_PROBE=1 ./hack/record-gcp`.
  3. Both fixtures passed all 7/7 automated validation checks (`V1`-`V7`), verified zero-diff re-reconciliation, and deleted cleanly.
  4. Updated `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` via `WRITE_GOLDEN_OUTPUT=1 go test ./tests/apichecks/... -run TestCRDFieldPresenceInTestsForAlpha`.

### [2026-11-14] Greenfield: MockGCP and Alignment for ComputeInterconnectGroup
- **Context**: Implementing MockGCP and aligning golden HTTP logs for `ComputeInterconnectGroup` under `compute.cnrm.cloud.google.com/v1alpha1` (issue #15663) following Greenfield Step 3 (`kcc-direct-mockgcp-implementer/SKILL.md`).
- **Implementation & Alignment**:
  1. Implemented `InterconnectGroupsV1` mock service under `mockgcp/mockcompute/interconnectgroupsv1.go` providing CRUD operations (`Get`, `Insert`, `Patch`, `Delete`, `List`) backed by MockGCP storage and `startGlobalLRO`.
  2. Registered `InterconnectGroupsV1` in `MockService.Register` (gRPC) and `MockService.NewHTTPMux` (HTTP gateway) in `mockgcp/mockcompute/service.go`.
  3. Added `ComputeInterconnectGroup` to supported mock GCP GroupKinds in `config/tests/samples/create/harness.go`.
  4. Handled default population and dynamic behavior:
    - Set default `description: ""` when not provided.
    - Set `kind: "compute#InterconnectGroup"`.
    - Populated `physicalStructure: {}`.
    - Populated `configured.topologyCapability` dynamically based on `intent.topologyCapability`: when `NO_SLA` returns `supportedSla: "NO_SLA"`; when requiring SLAs (e.g. `PRODUCTION_NON_CRITICAL`) without interconnects, includes `intendedCapabilityBlockers` of type `NO_INTERCONNECTS`.
    - Handled update masks in `Patch` (`description`, `intent`, `interconnects`).
  5. Normalized `etag` to `PlaceholderFingerprint` in `cleanComputeResource` (`mockgcp/mockcompute/normalize.go`).
- **Verification**:
  - `hack/compare-mock "fixtures/computeinterconnectgroup"` passed cleanly with zero errors.
  - `go test -v ./pkg/test/resourcefixture -run 'TestGoldenLogAlignment/compute/v1alpha1/computeinterconnectgroup'` passed with zero diffs across both minimal and maximal fixtures.
  - `./dev/ci/presubmits/tests-e2e-fixtures-suite compute` passed (192/192 tests pass).
  - Authentic real-GCP baseline logs (`_http.log`, `_audit_probe.log`) remain untouched.

### [2026-11-14] Greenfield Controller, Fuzzer, and E2E Fixtures for ComputeGlobalVMExtensionPolicy
- **Context**: Implementing direct controller, fuzzer, and real-GCP recorded E2E fixtures for `ComputeGlobalVMExtensionPolicy` (issue #15617).
- **Findings & Implementation**:
  1. **Client**: Upgraded `cloud.google.com/go/compute` from `v1.63.0` to `v1.64.0` in `go.mod` and `mockgcp/go.mod` to access `GlobalVmExtensionPoliciesClient` (`gcp.NewGlobalVmExtensionPoliciesRESTClient(ctx, opts...)`).
  2. **Controller Logic**: Implemented `GlobalVmExtensionPolicyAdapter` satisfying all 5 canonical Greenfield controller standards:
     - Configured REST client options via `m.config.RESTClientOptions()`.
     - Called `common.NormalizeGreenfieldReferences(ctx, reader, obj, nil)` first in `AdapterForObject`.
     - Obtained identity via `obj.GetIdentity` (`ComputeGlobalVMExtensionPolicyIdentity`).
     - Defaulted `rolloutOperation.rolloutInput.predefinedRolloutPlan` to `FAST_ROLLOUT` on `Create` and `Update` if unspecified, preventing Compute Engine 503 Internal Error caused by missing rollout plan on global policies.
     - Implemented `Delete` by passing `predefinedRolloutPlan: "FAST_ROLLOUT"` in the request body to `/delete` POST RPC as required by Compute Engine API for GlobalVmExtensionPolicies.
     - Registered `ComputeGlobalVMExtensionPolicy` in `pkg/controller/resourceconfig/static_config.go` with `ReconcilerTypeDirect`.
  3. **Httplogreport Validator**: Updated `pkg/test/httplogreport/logparser/entry.go` `IsDelete()` to recognize Compute Engine's `POST .../delete` endpoint pattern as a valid deletion RPC for V4 Delete checks.
  4. **Fuzzer & Mappers**: Implemented mappers in `computeglobalvmextensionpolicy_mapper.go` and generated `computeglobalvmextensionpolicy_fuzzer.generated.go`. Verified with `FOCUS=ComputeGlobalVMExtensionPolicy go test -v ./pkg/fuzztesting/fuzztests/ -run TestFocusedMappers`.
  5. **E2E Golden Testing**: Authored minimal and maximal test fixtures with `ops-agent` extensions and recorded authentic golden logs against real GCP using `./hack/record-gcp`. Passed all V1-V7 checks, steady-state re-reconciliation, and deletion. Verified all compute fixtures with `./dev/ci/presubmits/tests-e2e-fixtures-suite compute`.

### [2026-11-14] Greenfield MockGCP and Alignment for ComputeGlobalVMExtensionPolicy
- **Context**: Implementing Phase 3 (MockGCP and Alignment) for `ComputeGlobalVMExtensionPolicy` (issue #15657).
- **Findings & Implementation**:
  1. **Mock Service**: Implemented `GlobalVmExtensionPoliciesV1` in `mockgcp/mockcompute/globalvmextensionpoliciesv1.go` with `Get`, `Insert`, `Update`, and `Delete` endpoints, and registered it on `runtime.ServeMux` in `mockgcp/mockcompute/service.go`.
  2. **URL Routing**: Handled GET, POST, and PATCH under `/compute/v1/projects/{project}/global/vmExtensionPolicies`, as well as Compute Engine's custom `POST /delete` action (`/compute/v1/projects/{project}/global/vmExtensionPolicies/{global_vm_extension_policy}/delete`).
  3. **Rollout Operation Simulation**: Populated `rolloutOperation` with initial location rollout statuses (`LOCATION_ROLLOUT_STATE_NOT_STARTED`) across all Compute Engine global rollout zones, and maintained `previousRollout` state (`STATE_CANCELLED`) on updates to match GCP's rollout lifecycle.
  4. **Normalizers & Golden Log Alignment**:
     - Normalized `.status.observedState.rolloutOperation` in `tests/e2e/normalize.go` and `delete(v, "rolloutOperation")` in `golden_alignment_test.go` to eliminate non-deterministic diffs caused by dynamic rollout timestamps and asynchronous background rollout progress across 129 GCP zones during real GCP runs.
     - Enabled `ComputeGlobalVMExtensionPolicy` in `config/tests/samples/create/harness.go`.
- **Verification**:
  - Ran `hack/compare-mock` for both minimal and maximal fixtures; generated `_http_mock.log` files with zero diffs and passed re-reconciliation and deletion steps.
  - Verified `TestGoldenLogAlignment` and `TestRealHTTPLogsDoNotContainMockGCP` pass cleanly.
  - Verified `./dev/ci/presubmits/tests-e2e-fixtures-suite compute` passes all 192 fixtures.

### [2026-11-14] Greenfield Step 2: Direct controller, E2E fixtures, and fuzzer for ComputeStoragePool
- **Context**: Greenfield implementation of direct controller, round-trip fuzzer, and real-GCP recorded E2E fixtures for `ComputeStoragePool` (`compute.cnrm.cloud.google.com/v1alpha1`, issue #15668).
- **Client & Reconciliation**:
  1. `ComputeStoragePool` is a zonal resource interacted with using GAPIC client `compute.StoragePoolsClient` (`compute.NewStoragePoolsRESTClient`).
  2. Implemented `StoragePoolAdapter` handling `Find`, `Create` (`gcpClient.Insert`), `Update` (`gcpClient.Update`), `Delete` (`gcpClient.Delete`), and `Export`.
  3. Registered `ComputeStoragePool` in `pkg/controller/resourceconfig/static_config.go` with `DefaultController: k8s.ReconcilerTypeDirect`.
  4. Normalized `storagePoolType` in `CompareGreenfieldSpec` to relative type name to avoid spurious diffs between user-specified short/project forms and GCP's returned absolute URLs.
  5. Implemented `qualifyStoragePoolType` on `Create` so short names like `hyperdisk-balanced` are automatically fully qualified to `projects/{project}/zones/{zone}/storagePoolTypes/{type}`.
- **GCP API Invariants & Test Fixtures**:
  1. `StoragePools` API requires provisioned IOPS to be an exact multiple of 10,000 for `hyperdisk-balanced`.
  2. `description` is create-only in GCP Compute Engine `StoragePools` (the API ignores `description` on `update`, so `update.yaml` keeps the initial description).
  3. Storage pool creation has strict hourly operation limits per zone on GCP (`RESOURCE_OPERATION_RATE_EXCEEDED`). Zonal distribution across fixtures (`us-central1-a` for minimal, `us-east4-a` for maximal) prevented hitting creation limits.
- **Verification**:
  1. Fuzzer round-trip test (`FOCUS=ComputeStoragePool`) passes with 200 seeds.
  2. Real GCP golden logs (`_http.log`, `_generated_object_*.golden.yaml`, `_identities.yaml`) recorded with `RECORD_AUDIT_PROBE=1 ./hack/record-gcp` for both `computestoragepool-minimal` and `computestoragepool-maximal`. Both fixtures passed all 7 automated validation checks (V1-V7) including re-reconciliation.
  3. Re-recorded `tests/apichecks/testdata/exceptions/alpha-missingfields.txt`, removing all 9 exception entries for `computestoragepools`.

### [2026-11-14] Greenfield Step 3: MockGCP Implementation and Alignment for ComputeStoragePool
- **Context**: Implementing MockGCP service emulation and test log alignment for `ComputeStoragePool` (`compute.cnrm.cloud.google.com/v1alpha1`, issue #15684) following Greenfield Step 3 (`kcc-direct-mockgcp-implementer/SKILL.md`).
- **Mock Service Implementation**:
  1. Added `StoragePoolsV1` under `mockgcp/mockcompute/storagepoolsv1.go` implementing `Get`, `Insert`, `Update`, `Delete`, and `List` on `pb.UnimplementedStoragePoolsServer`.
  2. Handled standard GCP Compute response defaults on create/read (`kind: "compute#storagePool"`, `state: "READY"`, `capacityProvisioningType: "ADVANCED"`, `performanceProvisioningType: "ADVANCED"`, `description: ""`, self-links, and nested `status` with `maxTotalProvisionedDiskCapacityGb = poolProvisionedCapacityGb * 10`).
  3. Qualified `storagePoolType` to absolute self-link URL matching real GCP behavior.
  4. Registered `pb.RegisterStoragePoolsServer` and `pb.RegisterStoragePoolsHandler` in `mockgcp/mockcompute/service.go`.
  5. Added `ComputeStoragePool` to allowed mock kinds in `config/tests/samples/create/harness.go`.
- **Verification**:
  1. Generated `_http_mock.log` for both `computestoragepool-minimal` and `computestoragepool-maximal`.
  2. Verified 0 diffs against authentic real-GCP golden logs via `TestGoldenLogAlignment/compute/v1alpha1/computestoragepool` and `hack/compare-mock`.
  3. Ran `./dev/ci/presubmits/tests-e2e-fixtures-suite compute` with 192/192 tests passing.

### [2026-11-14] Greenfield Controller, Fuzzer, and E2E Fixtures for ComputeInterconnectAttachmentGroup
- **Context**: Implementing direct controller, fuzzer, and real-GCP recorded E2E fixtures for `ComputeInterconnectAttachmentGroup` (issue #15678).
- **Findings & Implementation**:
  1. **Client & API Semantics**: GCP Compute Engine API v1 exposes `InterconnectAttachmentGroups` via `InterconnectAttachmentGroupsClient` (`gcp.NewInterconnectAttachmentGroupsRESTClient(ctx, opts...)`). Handled `Insert` (POST), `Get` (GET), `Patch` (PATCH with `updateMask`), and `Delete` (DELETE) operations, awaiting Compute global operations LROs via `op.Wait(ctx)`.
  2. **Controller Logic**: Implemented `InterconnectAttachmentGroupAdapter` satisfying all Greenfield direct controller standards:
     - Configured REST client options via `m.config.RESTClientOptions()`.
     - Called `common.NormalizeGreenfieldReferences(ctx, reader, obj, nil)` in `AdapterForObject`.
     - Used `ComputeInterconnectAttachmentGroupIdentity` (`obj.GetIdentity`) to resolve project and interconnect attachment group name.
     - In `Update`, used `common.CompareGreenfieldSpec` with `mergedDesiredProto`, formatted `UpdateMask` as comma-separated paths, and reported diffs via `structuredreporting.ReportDiff`.
     - Ensured `setStatus` is called on all paths including no-op updates.
  3. **Fuzzer**: Autogenerated `computeinterconnectattachmentgroup_fuzzer.generated.go` via `controllerbuilder generate-fuzzer --prepopulate-resource`. Verified round-trip fidelity with `FOCUS=ComputeInterconnectAttachmentGroup go test ./pkg/fuzztesting/fuzztests -run TestFocusedMappers`.
  4. **E2E Golden Testing**: Authored minimal and maximal test fixtures with valid availability SLAs (`NO_SLA` in minimal, `PRODUCTION_CRITICAL` updated to `PRODUCTION_NON_CRITICAL` in maximal). Successfully executed and recorded golden HTTP traffic against real GCP (`RECORD_AUDIT_PROBE=1 ./hack/record-gcp`), verifying V1-V7 validation checks, zero-diff re-reconciliation, and clean deletion.
  5. **Static Config & Exceptions**: Registered direct controller in `pkg/controller/resourceconfig/static_config.go` and updated `tests/apichecks/testdata/exceptions/alpha-missingfields.txt`. All unit tests, API checks, and E2E tests pass cleanly.

### [2026-11-14] Greenfield MockGCP and Alignment for ComputeInterconnectAttachmentGroup
- **Context**: Implementing Phase 3 (MockGCP and Alignment) for `ComputeInterconnectAttachmentGroup` (issue #15701).
- **Findings & Implementation**:
  1. **Mock Service**: Implemented `InterconnectAttachmentGroupsV1` in `mockgcp/mockcompute/interconnectattachmentgroupsv1.go` supporting `Get`, `Insert`, `Patch`, `Delete`, and `List` operations using GAPIC computepb types and global LRO emulation (`startGlobalLRO`).
  2. **Service Registration**: Registered `InterconnectAttachmentGroupsServer` on gRPC server and `InterconnectAttachmentGroupsHandler` on `runtime.ServeMux` in `mockgcp/mockcompute/service.go`.
  3. **Sample Harness**: Added `ComputeInterconnectAttachmentGroup` to supported mock resources in `config/tests/samples/create/harness.go`.
  4. **Dynamic Behavior & Defaults**:
     - Defaulted `description: ""` when not provided.
     - Set `kind: "compute#interconnectAttachmentGroup"`.
     - Populated `logicalStructure: {}`.
     - Dynamically populated `configured.availabilitySla`: when `intent.availabilitySla` is `NO_SLA` (or unset), sets `effectiveSla: "NO_SLA"` without blockers; when requiring SLAs (e.g. `PRODUCTION_CRITICAL` or `PRODUCTION_NON_CRITICAL`) without attachments, sets `effectiveSla: "NO_SLA"` and includes `intendedSlaBlockers` with `NO_ATTACHMENTS` blocker type, documentation link, and explanation.
     - Supported field paths in `Patch` with `updateMask` (`description`, `intent`, `attachments`, `interconnectGroup`).
     - Etag computation via `computeFingerprint(obj)`.
- **Verification**:
  - Ran `hack/compare-mock "fixtures/computeinterconnectattachmentgroup"` for both minimal and maximal fixtures; generated `_http_mock.log` files with zero diffs against authentic real GCP golden logs.
  - Verified `TestGoldenLogAlignment` passes with zero errors for both fixtures.
  - Verified `./dev/ci/presubmits/tests-e2e-fixtures-suite compute` passes all 196 tests.
  - Authentic real-GCP baseline logs (`_http.log`, `_audit_probe.log`) remain untouched.

### [2026-11-16] Greenfield Step 1a: Prepopulate ComputeHealthSource
- **Context**: Prepopulating direct KRM types, IdentityV2, reference, CRD, and `judgement_queue.yaml` for `ComputeHealthSource` (issue #15831).
- **Proto & Service Details**:
  - `HealthSource` is a regional resource under `projects/{project}/regions/{region}/healthSources/{healthSource}` managed via the `RegionHealthSources` service in Google Cloud Compute API v1.
  - The resource is present in `cloud.google.com/go/compute/apiv1/computepb` (`HealthSource`, `RegionHealthSourcesClient`), but was missing from the pinned `apis/git.versions` commit (`1765b559c4`).
  - Following the established pattern for Compute resources (e.g. `HealthAggregationPolicy`, `VmExtensionPolicy`, `CrossSiteNetwork`), patched `dev/tools/controllerbuilder/generate-proto.sh` to include `HealthSource` messages and `RegionHealthSources` service in `google/cloud/compute/v1/compute.proto`.
- **Implementation**:
  1. Configured dedicated `generate-types` (with `--prepopulate-resource`) and `generate-identity` commands for `ComputeHealthSource:HealthSource` in `apis/compute/generate.sh`.
  2. Executed `./apis/compute/generate.sh` to scaffold `computehealthsource_types.go`, `computehealthsource_identity.generated.go`, `computehealthsource_reference.generated.go`, `computehealthsource_identity_generated_test.go`, and CRD manifests.
  3. Added `ComputeHealthSource` to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
  4. Updated `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` via `WRITE_GOLDEN_OUTPUT=1 go test ./tests/apichecks/... -run TestCRDFieldPresenceInTestsForAlpha`.
  5. Kept all review entries in `apis/compute/judgement_queue.yaml` with `status: open` for Step 1b triage.
- **Verification**:
  - Identity conformance tests (`TestComputeHealthSourceIdentity_Conformance`) pass cleanly.
  - All apichecks tests pass (`tests/apichecks/...`).
  - CAIS identity tests (`pkg/gcpurls` and `pkg/cli/powertools/cais`) pass cleanly.
  - Generation is idempotent. Package build (`apis/compute/...` and `pkg/controller/direct/compute/...`) succeeds.

### [2026-11-16] Greenfield: Prepopulate types, identity, and judgement queue for ComputeInstantSnapshotGroup
- **Context**: Greenfield implementation of `ComputeInstantSnapshotGroup` under `compute.cnrm.cloud.google.com/v1alpha1` (issue #15803) following Greenfield Step 1a (`prepopulate/SKILL.md`).
- **Proto & Services**: `InstantSnapshotGroup` is a GA resource under Google Cloud Compute Engine v1 (and present in `cloud.google.com/go/compute/apiv1/computepb`), but was not present in the pinned googleapis commit in `.build/third_party/googleapis`. Following existing precedents in `dev/tools/controllerbuilder/generate-proto.sh` (e.g. `CrossSiteNetwork`, `GlobalVmExtensionPolicy`, `HealthAggregationPolicy`), patched `google/cloud/compute/v1/compute.proto` to include `InstantSnapshotGroup` messages and `InstantSnapshotGroups` / `RegionInstantSnapshotGroups` services.
- **Prepopulation**:
  1. Configured `apis/compute/generate.sh` with `generate-types --prepopulate-resource` and `generate-identity` for `ComputeInstantSnapshotGroup:InstantSnapshotGroup`.
  2. Scaffolded `apis/compute/v1alpha1/computeinstantsnapshotgroup_types.go`, `types.generated.go`, and updated deepcopy implementations.
  3. Generated deterministic `IdentityV2` and `refs.Ref` implementations along with conformance test `TestComputeInstantSnapshotGroupIdentity_Conformance`.
  4. Added `ComputeInstantSnapshotGroup` to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
  5. Recorded review items in `apis/compute/judgement_queue.yaml` with status `open` for Step 1b triage.
  6. Updated `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` via golden test runner.
- **Verification**: All unit tests in `apis/compute/v1alpha1`, `pkg/gcpurls`, and `tests/apichecks` pass cleanly.

### [2026-11-16] Greenfield: Triage judgement queue and finalize direct KRM types and identity for ComputeInstantSnapshotGroup
- **Context**: Triaged and finalized direct KRM types, identity, and references for `ComputeInstantSnapshotGroup` (issue #15820) following Greenfield Step 1b (`judgement/SKILL.md`).
- **Judgement Queue Resolutions & Learnings**:
  1. `untriaged-bulk-generation`: Resolved after triaging all fields, omissions, references, and KRM conventions.
  2. `identity-multi-pattern`: `InstantSnapshotGroup` can be created either for a zone or for a region in GCP Compute Engine (`projects/{project}/zones/{zone}/instantSnapshotGroups/{instantSnapshotGroup}` or `projects/{project}/regions/{region}/instantSnapshotGroups/{instantSnapshotGroup}`). Promoted `ComputeInstantSnapshotGroupIdentity` to a handwritten implementation supporting both zonal and regional templates (`ZonalComputeInstantSnapshotGroupIdentityFormat` and `RegionalComputeInstantSnapshotGroupIdentityFormat`) matching `ComputeInstantSnapshot` and `ComputeDisk` conventions. Removed `ComputeInstantSnapshotGroup` from `generate-identity` in `apis/compute/generate.sh`.
  3. `verify-resource-docs-link`: Corrected resource documentation link to `https://cloud.google.com/compute/docs/reference/rest/v1/instantSnapshotGroups` and removed guess annotations.
  4. `location-parent-unknown`: Verified `InstantSnapshotGroup` can be zonal or regional. Kept `spec.location` as a required string (`Location string`) representing the zone or region name matching `ComputeDisk` and `ComputeInstantSnapshot` patterns.
  5. `location-or-parent-ref` and `well-known-output-only-pattern-in-comment` for `region` and `zone`: Proto comments indicate `region` and `zone` are output-only URLs. Removed them from `ComputeInstantSnapshotGroupSpec` and moved to `ComputeInstantSnapshotGroupObservedState.region` and `ComputeInstantSnapshotGroupObservedState.zone`.
  6. `possible-reference-by-name` on `resourceStatus.sourceInfo.consistencyGroupID`: Marked `not-applicable` because `resourceStatus` is output-only server-set state. Moved `resourceStatus` from `ComputeInstantSnapshotGroupSpec` to `ComputeInstantSnapshotGroupObservedState.resourceStatus`.
  7. `possible-status-field-in-spec` and `well-known-output-only-pattern-in-comment` on `status`: Confirmed `status` is output-only enum in proto. Removed from Spec and moved to `ComputeInstantSnapshotGroupObservedState.status`.
  8. `server-set-field-placed` on `creationTimestamp`, `id`, `kind`, `selfLink`, and `selfLinkWithId`: Confirmed server-generated output-only fields; verified placement in `ComputeInstantSnapshotGroupObservedState` and removed guess markers.
  9. `source_consistency_group`: Modeled as typed reference `SourceConsistencyGroupRef *computev1beta1.ComputeResourcePolicyRef` with `// +kcc:proto:field=google.cloud.compute.v1.InstantSnapshotGroup.source_consistency_group`. `generate-mapper` automatically maps to/from the proto string field.
- **Verification**:
  - Re-ran `./apis/compute/generate.sh` and verified CRD generation, mappers, deepcopy code.
  - Implemented unit tests in `computeinstantsnapshotgroup_identity_test.go` covering zonal and regional identity parsing, parent string formatting, and URLs.
  - Updated `tests/apichecks/testdata/exceptions/alpha-missingfields.txt`.
  - All unit tests (`apis/compute/...`), conformance identity tests, CAIS golden tests (`pkg/cli/powertools/cais/...`), and API checks (`tests/apichecks/...`) pass cleanly.

### [2026-11-16] Greenfield Step 1b: Triage judgement queue and finalize direct KRM types and identity for ComputeHealthSource
- **Context**: Triaged and finalized direct KRM types, identity, and references for `ComputeHealthSource` (issue #15853) following Greenfield Step 1b (`judgement/SKILL.md`).
- **Judgement Queue Resolutions & Learnings**:
  1. `untriaged-bulk-generation`: Resolved after triaging all spec and status fields, omissions, docs link, output-only fields, and KRM conventions.
  2. `verify-resource-docs-link`: Verified and updated `+kcc:source:resource-docs` link to `https://cloud.google.com/compute/docs/reference/rest/v1/regionHealthSources`.
  3. `location-parent-unknown`: Verified `HealthSource` is a regional resource under `projects/{project}/regions/{region}/healthSources/{healthSource}`. Kept `spec.projectRef` (`*refsv1beta1.ProjectRef` with `// +required`) and `spec.location` (`string` with `// +required`, representing region name) matching Compute conventions (`ComputeNetworkAttachment`, `ComputeHealthAggregationPolicy`).
  4. `location-or-parent-ref` on `spec.region`: The proto field `region` is an output-only URL string set by GCP server. Removed `spec.region` from `ComputeHealthSourceSpec` and moved it to `ComputeHealthSourceObservedState.Region`.
  5. `possible-reference-by-sibling` on `.spec.healthAggregationPolicy`: Converted `HealthAggregationPolicy *string` to `HealthAggregationPolicyRef *ComputeHealthAggregationPolicyRef` in `ComputeHealthSourceSpec`. `generate-mapper` automatically maps to/from proto string field.
  6. `server-set-field-placed` on `creationTimestamp`, `id`, `kind`, `selfLink`, and `selfLinkWithID`: Confirmed output-only server-set fields and removed guess placement annotations.
- **Verification**:
  - Re-ran `./apis/compute/generate.sh` and verified CRD generation, mappers, deepcopy code.
  - Re-recorded `tests/apichecks/testdata/exceptions/alpha-missingfields.txt`.
  - All unit tests (`apis/compute/...`), conformance identity tests, and API checks (`tests/apichecks/...`) pass cleanly.

### [2026-11-14] Greenfield: Prepopulate direct KRM types, identity, and judgement queue for ComputeRolloutPlan
- **Context**: Prepopulating direct KRM types, identity, and judgement queue for `ComputeRolloutPlan` (issue #15642) following Greenfield Step 1a (`prepopulate/SKILL.md`).
- **Proto & Client Upgrade**:
  - `RolloutPlan` is defined in Google Cloud Compute API v1 (`google/cloud/compute/v1/compute.proto`) and managed via the `RolloutPlans` service with global scope `projects/{project}/global/rolloutPlans/{rolloutPlan}`.
  - Appended `RolloutPlan` messages and service definitions copied verbatim from `google/cloud/compute/v1/compute.proto` (commit `7e7f1e9533723bcf3821e681e564b27f92fd46f5`) to `dev/tools/controllerbuilder/generate-proto.sh`, following the established `HealthSource` pattern.
- **Scaffolding & Mapper Fix**:
  - Configured `apis/compute/generate.sh` with `generate-types --prepopulate-resource` and `generate-identity` using `--pattern ComputeRolloutPlan="projects/{project}/global/rolloutPlans/{rolloutPlan}"`.
  - Created `pkg/controller/direct/compute/computerolloutplan_mapper.go` with minimal hand-written mapper functions for `RolloutPlanWaveValidationTimeBasedValidationMetadata` which was skipped by `generate-mapper` due to its `*Metadata` suffix.
  - Added `ComputeRolloutPlan` to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
- **Verification**:
  - Identity conformance tests (`TestComputeRolloutPlanIdentity_Conformance`), unit tests (`apis/compute/...`, `pkg/controller/direct/compute/...`), CRD generation, and API checks (`tests/apichecks/...`) all pass cleanly.

### [2026-11-14] Greenfield: Triage judgement queue and finalize direct KRM types and identity for ComputeRolloutPlan
- **Context**: Triaged and finalized direct KRM types, identity, and references for `ComputeRolloutPlan` (issue #15677) following Greenfield Step 1b (`judgement/SKILL.md`).
- **Judgement Queue Resolutions & Learnings**:
  1. `untriaged-bulk-generation`: Resolved after triaging all fields, omissions, references, and KRM conventions.
  2. `identity-multi-pattern` & `identity-root-unknown`: Verified `RolloutPlan` is a global resource parented by project (`projects/{project}/global/rolloutPlans/{rolloutPlan}`) in compute v1. Marked `spec.projectRef` as required (`// +required`) and removed `spec.location`.
  3. `verify-resource-docs-link`: Corrected resource documentation link to `https://cloud.google.com/compute/docs/reference/rest/v1/rolloutPlans`.
  4. `location-parent-unknown`: Dropped `spec.location` as `ComputeRolloutPlan` is a global resource parented by project.
  5. `possible-reference-by-description` on `.spec.waves[].selectors[].resourceHierarchySelector` fields: Moved `RolloutPlanWaveSelectorResourceHierarchySelector` to `computerolloutplan_types.go` and converted `includedFolders`, `includedOrganizations`, and `includedProjects` to `IncludedFolderRefs []refsv1beta1.FolderRef`, `IncludedOrganizationRefs []refsv1beta1.OrganizationRef`, and `IncludedProjectRefs []refsv1beta1.ProjectRef`. `controllerbuilder generate-mapper` automatically maps these slice references to/from proto string slices via `.External`.
  6. `well-known-output-only-pattern-in-comment` on `waves[].number`: In proto, `number` is marked `Output only. The wave number.` Moved `RolloutPlanWave` to `computerolloutplan_types.go` without `number` in Spec, created `RolloutPlanWaveObservedState` containing `number`, and added `Waves []RolloutPlanWaveObservedState` under `ComputeRolloutPlanObservedState`. `generate-mapper` automatically generates `RolloutPlanWaveObservedState_v1alpha1_FromProto`.
  7. `server-set-field-placed` on `creationTimestamp`, `id`, `kind`, `selfLink`, and `selfLinkWithID`: Confirmed server-generated output-only fields; verified placement in `ComputeRolloutPlanObservedState` and removed `+kcc:guess` comments.
- **Verification**:
  - Re-ran `./apis/compute/generate.sh` and verified CRD generation, mappers, deepcopy code.
  - Updated `tests/apichecks/testdata/exceptions/alpha-missingfields.txt`.
  - All unit tests (`apis/compute/...`), conformance identity tests, and API checks (`tests/apichecks/...`) pass cleanly.

### [2026-11-17] Greenfield: Implement direct controller, E2E fixtures, and fuzzer for ComputeRolloutPlan
- **Context**: Implementing the direct controller, round-trip fuzzer, and real-GCP recorded E2E fixtures for `ComputeRolloutPlan` under `compute.cnrm.cloud.google.com/v1alpha1` (issue #15893) following Greenfield Step 2 (`generated/SKILL.md`).
- **Direct Controller (`pkg/controller/direct/compute/computerolloutplan_controller.go`)**:
  - Implemented `RolloutPlanAdapter` using GAPIC REST client `compute.NewRolloutPlansRESTClient`.
  - Implemented `AdapterForURL` for export support.
  - Implemented immutability enforcement in `Update`: GCP Compute Engine RolloutPlans are immutable (no update or patch RPC exists on the `RolloutPlansClient`). Any spec drift detected by `common.CompareGreenfieldSpec` surfaces exact diffs via `structuredreporting.ReportDiff` and returns an error explaining immutability; steady-state re-reconciliation calls `setStatus` with zero mutations.
  - Handled `Create`, `Find`, `Get`, and `Delete`, waiting on LROs via `op.Wait(ctx)`.
- **Round-Trip Fuzzer (`pkg/controller/direct/compute/computerolloutplan_fuzzer.generated.go`)**:
  - Generated via one-shot `controllerbuilder generate-fuzzer --prepopulate-resource`.
  - Verified 100% round-trip fidelity with `FOCUS=ComputeRolloutPlan go test -v ./pkg/fuzztesting/fuzztests -run TestFocusedMappers`.
- **Static Configuration (`pkg/controller/resourceconfig/static_config.go`)**:
  - Registered `ComputeRolloutPlan` with `DefaultController: k8s.ReconcilerTypeDirect`.
- **E2E Golden Testing**:
  - Created `computerolloutplan-minimal` and `computerolloutplan-maximal` fixtures under `pkg/test/resourcefixture/testdata/basic/compute/v1alpha1/computerolloutplan/`.
  - Recorded authentic golden logs against real GCP project `cnrm-barni-4` using `hack/record-gcp`. Both minimal and maximal fixtures passed all 7 automated lifecycle validation checks (V1–V7).
  - Omitted `update.yaml` as `ComputeRolloutPlan` is immutable on GCP.
  - Note on `resourceHierarchySelector.includedProjects`: Real GCP requires project numbers (`projects/{projectNumber}`) in `includedProjects`. Using `external: projects/${projectNumber}` in the test fixture resolved format validation errors.
- **Exceptions & Presubmit Checks**:
  - Synchronized `tests/apichecks/testdata/exceptions/alpha-missingfields.txt`.
  - Verified all tests in `apis/compute/...`, `pkg/controller/direct/compute/...`, `tests/apichecks/...`, `pkg/gcpurls/...`, and `pkg/test/resourcefixture/...` pass cleanly.

### [2026-11-17] Greenfield Step 2: Implement direct controller, E2E fixtures, and fuzzer for ComputeHealthSource
- **Context**: Implemented direct controller, round-trip KRM fuzzer, and real-GCP recorded E2E fixtures for `ComputeHealthSource` (issue #15888) following Greenfield Step 2 (`generated/SKILL.md`).
- **Implementation & Learnings**:
  1. Generated direct controller and round-trip fuzzer with one-shot `controllerbuilder generate-controller` and `generate-fuzzer --prepopulate-resource`.
  2. The Compute Engine API uses `RegionHealthSourcesClient` (`gcp.NewRegionHealthSourcesRESTClient`) with operations `Get`, `Insert`, `Patch`, and `Delete`.
  3. `AdapterForObject` calls `common.NormalizeGreenfieldReferences` first, followed by `obj.GetIdentity`.
  4. In `Update`, used `common.CompareGreenfieldSpec` with `canonicalizeComputeURL` and `canonicalizeComputeURLs` to normalize URL references (`refs.TrimComputeURIPrefix`), and passed `resource.Fingerprint = a.actual.Fingerprint` for optimistic locking required by Compute API `Patch`.
  5. Tested and verified round-trip fuzzer (`FOCUS=ComputeHealthSource go test -v ./pkg/fuzztesting/fuzztests -run TestFocusedMappers`) for both Spec and Status across 200 seeds.
  6. Created minimal and maximal E2E fixtures with dependencies `ComputeHealthCheck`, `ComputeBackendService` (internal passthrough TCP load balancing), and `ComputeHealthAggregationPolicy`. Tested in-place updates mutating `description` and updating `healthAggregationPolicyRef`.
  7. Recorded golden files against live GCP (`cnrm-barni-4`) with `RECORD_AUDIT_PROBE=1 ./hack/record-gcp "fixtures/computehealthsource"`. Both `computehealthsource-minimal` and `computehealthsource-maximal` passed all 7/7 automated HTTP lifecycle validation checks (`_http_report.md`).

### [2026-11-18] Greenfield Step 1a: Prepopulate ComputeInstanceGroupManagerResizeRequest
- **Context**: Prepopulated direct KRM types, identity, reference, mapper, and judgement queue for `ComputeInstanceGroupManagerResizeRequest` under `compute.cnrm.cloud.google.com/v1alpha1` (issue #15994).
- **Identity Pattern**:
  - `InstanceGroupManagerResizeRequest` in `google.cloud.compute.v1` is a zonal resource under `instanceGroupManagers`: `projects/{project}/zones/{zone}/instanceGroupManagers/{instanceGroupManager}/resizeRequests/{resizeRequest}`.
  - Specified `--pattern ComputeInstanceGroupManagerResizeRequest="projects/{project}/zones/{zone}/instanceGroupManagers/{instanceGroupManager}/resizeRequests/{resizeRequest}"` in `generate-identity` to disambiguate from discovery patterns.
- **Verification**:
  - `generate-types` and `generate-identity` ran successfully with `--prepopulate-resource`.
  - Added `ComputeInstanceGroupManagerResizeRequest` to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
  - Regenerated CRDs, mappers, deepcopy, and types. Confirmed idempotency.
  - Conformance and unit tests passed in `apis/compute/v1alpha1`.
  - Updated `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` and verified `tests/apichecks/...` passes.
  - Verified `pkg/cli/powertools/cais/...` passes.

### [2026-11-18] Greenfield Step 1b: Triage Judgement Queue and Finalize Direct KRM Types for ComputeInstanceGroupManagerResizeRequest
- **Context**: Triaged `apis/compute/judgement_queue.yaml` and finalized direct KRM types, identity, and reference for `ComputeInstanceGroupManagerResizeRequest` under `compute.cnrm.cloud.google.com/v1alpha1` (issue #16029).
- **Findings & Triage Decisions**:
  1. **Single Parent Hierarchy**: `InstanceGroupManagerResizeRequest` is a child resource under `InstanceGroupManager`: `projects/{project}/zones/{zone}/instanceGroupManagers/{instanceGroupManager}/resizeRequests/{resizeRequest}`. Following `PARENT_AND_IDENTITY.md` Case B, replaced `ProjectRef` and `Location` with a single required immutable `ParentRef *computev1beta1.ComputeInstanceGroupManagerRef`. Ancestor segments (project, zone, instanceGroupManager) are derived directly from the parent reference.
  2. **Output-Only Field Placement**: In `google.cloud.compute.v1.InstanceGroupManagerResizeRequest`, `state`, `status`, and `zone` are documented as `[Output only]` in proto comments without `google.api.field_behavior`. Removed them from `ComputeInstanceGroupManagerResizeRequestSpec` and placed them in `ComputeInstanceGroupManagerResizeRequestObservedState`.
  3. **Documentation Link**: Pointed `+kcc:source:resource-docs` to `https://cloud.google.com/compute/docs/reference/rest/v1/instanceGroupManagerResizeRequests` and removed the guess annotation.
  4. **Queue Resolution**: All 27 open items in `apis/compute/judgement_queue.yaml` for `ComputeInstanceGroupManagerResizeRequest` are marked resolved with appropriate resolution (`edited` or `accepted`) and technical rationale.
  5. **Verification**:
     - `dev/tasks/diff-crds` regenerated CRD cleanly with immutable `parentRef` and without output-only fields in spec.
     - `apis/compute/v1alpha1` conformance tests pass cleanly.
     - Golden tests in `tests/apichecks` and `pkg/cli/powertools/cais` pass cleanly.

### [2026-11-18] Greenfield: Prepopulate direct KRM types, identity, and judgement queue for ComputeCompositeHealthCheck
- **Context**: Prepopulating direct KRM types, identity, and judgement queue for `ComputeCompositeHealthCheck` (issue #16025) following Greenfield Step 1a (`prepopulate/SKILL.md`).
- **Proto & Client Support**:
  - `CompositeHealthCheck` is defined in Google Cloud Compute Engine v1 (`google.cloud.compute.v1`) and managed via the `RegionCompositeHealthChecks` service (`cloud.google.com/go/compute/apiv1.RegionCompositeHealthChecksClient`) with regional scope `projects/{project}/regions/{region}/compositeHealthChecks/{compositeHealthCheck}`.
  - Appended `CompositeHealthCheck` and `RegionCompositeHealthChecks` messages and service definitions from preview/compute v1 to `dev/tools/controllerbuilder/generate-proto.sh`, following the established Compute v1 pattern (`HealthSource`, `InstantSnapshotGroup`, `RolloutPlan`).
- **Scaffolding & Identity**:
  - Configured `apis/compute/generate.sh` with `generate-types --prepopulate-resource` and `generate-identity`.
  - Added `ComputeCompositeHealthCheck` to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
  - Generated `ComputeCompositeHealthCheck` types, deepcopy, CRD, identity, references, mapper, and judgement queue entries.
- **Verification**:
  - Added golden entries for `computecompositehealthchecks` to `tests/apichecks/testdata/exceptions/alpha-missingfields.txt`.
  - Verified `apis/compute/generate.sh` idempotency.
  - All tests in `apis/compute/...`, `pkg/controller/direct/compute/...`, and `tests/apichecks/...` passed cleanly.

### [2026-11-18] Greenfield: Prepopulate direct KRM types, identity, and judgement queue for ComputePublicAdvertisedPrefix
- **Context**: Prepopulating direct KRM types, identity, and judgement queue for `ComputePublicAdvertisedPrefix` (issue #16064) following Greenfield Step 1a (`prepopulate/SKILL.md`).
- **Proto & Client Support**:
  - `PublicAdvertisedPrefix` is defined in Google Cloud Compute Engine v1 (`google.cloud.compute.v1`) and managed via the `PublicAdvertisedPrefixes` service (`cloud.google.com/go/compute/apiv1.PublicAdvertisedPrefixesClient`) with global scope `projects/{project}/global/publicAdvertisedPrefixes/{publicAdvertisedPrefix}`.
- **Scaffolding & Identity**:
  - Added `generate-types --prepopulate-resource` and `generate-identity --pattern ComputePublicAdvertisedPrefix="projects/{project}/global/publicAdvertisedPrefixes/{publicAdvertisedPrefix}"` to `apis/compute/generate.sh`. Note that CAIS metadata contained `{{PUBLIC_DELEGATED_PREFIX}}` as placeholder for the advertised prefix name; specifying `--pattern` ensures clean struct field naming `PublicAdvertisedPrefix` matching KRM conventions.
  - Added `ComputePublicAdvertisedPrefix` to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
  - Generated `ComputePublicAdvertisedPrefix` types, deepcopy, CRD, identity, references, mapper, and judgement queue entries.
- **Verification**:
  - Added golden entries for `computepublicadvertisedprefixes` to `tests/apichecks/testdata/exceptions/alpha-missingfields.txt`.
  - Verified `apis/compute/generate.sh` idempotency.
  - All tests in `apis/compute/...`, `pkg/controller/direct/compute/...`, `pkg/gcpurls/...`, and `tests/apichecks/...` passed cleanly.

### [2026-11-19] Greenfield Step 2: Implement direct controller, E2E fixtures, and fuzzer for ComputePublicAdvertisedPrefix
- **Context**: Greenfield direct controller, E2E fixtures, and fuzzer for `ComputePublicAdvertisedPrefix` (issue #16112) following Greenfield Step 2 (`generated/SKILL.md`).
- **Implementation & Learnings**:
  1. Generated direct controller and round-trip fuzzer via one-shot `controllerbuilder generate-controller` and `generate-fuzzer --prepopulate-resource`.
  2. Compute Engine API uses `PublicAdvertisedPrefixesClient` (`gcp.NewPublicAdvertisedPrefixesRESTClient`) with operations `Get`, `Insert`, `Patch`, and `Delete`.
  3. `AdapterForObject` calls `common.NormalizeGreenfieldReferences` first, followed by `obj.GetIdentity`.
  4. In `Update`, used `common.CompareGreenfieldSpec` and passed `resource.Fingerprint = a.actual.Fingerprint` for optimistic locking required by Compute API `Patch`.
  5. The proto message contains `ipv6_access_type` which was not mapped in KRM; added `f.Unimplemented_NotYetTriaged(".ipv6_access_type")` to the fuzzer. Verified 200-seed round-trip fuzzer (`FOCUS=ComputePublicAdvertisedPrefix go test -v ./pkg/fuzztesting/fuzztests -run TestFocusedMappers`) passes cleanly for both Spec and Status.
  6. Registered `ComputePublicAdvertisedPrefix` in `pkg/controller/resourceconfig/static_config.go` with `generate_static_config.py`.
  7. Authored minimal (`computepublicadvertisedprefix-minimal`) and maximal (`computepublicadvertisedprefix-maximal`) E2E fixtures under `pkg/test/resourcefixture/testdata/basic/compute/v1alpha1/computepublicadvertisedprefix/` covering `projectRef`, `resourceID`, `ipCIDRRange`, `dnsVerificationIP`, `pdpScope`, and `description`, with in-place mutation of `description` in `update.yaml`.
  8. Synchronized `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` via `TestCRDFieldPresenceInTestsForAlpha`.
  9. Real GCP testing note: Creation on real GCP requires owning a public IP range and publishing an RPKI ROA with origin Google ASN 396982 (`The prefix ... has invalid ROA. Please create ROA with origin AS 396982.` / `Please use a public IP range owned by you.`); E2E golden traffic is therefore simulated and aligned through MockGCP in downstream graph steps (mockgcp / mockgcp-alignment).
### [2026-12-11] Greenfield: Prepopulate direct KRM types, identity, and judgement queue for ComputePreviewFeature
- **Context**: Prepopulating direct KRM types, identity, and judgement queue for `ComputePreviewFeature` (issue #17810) following Greenfield Step 1a (`prepopulate/SKILL.md`).
- **Proto & Client Support**:
  - `PreviewFeature` is defined in Google Cloud Compute Engine v1 (`google.cloud.compute.v1`) and managed via the `PreviewFeatures` service (`cloud.google.com/go/compute/apiv1.PreviewFeaturesClient`) with URL pattern `projects/{project}/global/previewFeatures/{previewFeature}`.
  - Appended `Date`, `PreviewFeature`, `PreviewFeatures`, and associated request/helper messages to `dev/tools/controllerbuilder/generate-proto.sh`, following the established Compute v1 pattern (`WireGroup`, `CrossSiteNetwork`, `InstantSnapshotGroup`, `RolloutPlan`, `CompositeHealthCheck`).
- **Scaffolding & Identity**:
  - Configured `apis/compute/generate.sh` with `generate-types --prepopulate-resource` and `generate-identity --pattern ComputePreviewFeature="projects/{project}/global/previewFeatures/{previewFeature}"`.
  - Added `ComputePreviewFeature` to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
  - Generated `ComputePreviewFeature` types, deepcopy, CRD, identity, references, mapper, and judgement queue entries.
- **Verification**:
  - Added golden entries for `computepreviewfeatures` to `tests/apichecks/testdata/exceptions/alpha-missingfields.txt`.
  - Verified `apis/compute/generate.sh` idempotency.
  - All tests in `apis/compute/...`, `pkg/controller/direct/compute/...`, and `tests/apichecks/...` passed cleanly.

### [2026-12-10] Greenfield: Prepopulate direct KRM types, identity, and judgement queue for ComputeWireGroup
- **Context**: Prepopulating direct KRM types, identity, and judgement queue for `ComputeWireGroup` (issue #17548) following Greenfield Step 1a (`prepopulate/SKILL.md`).
- **Proto & Client Support**:
  - `WireGroup` is defined in Google Cloud Compute Engine v1 (`google.cloud.compute.v1`) and managed via the `WireGroups` service (`cloud.google.com/go/compute/apiv1.WireGroupsClient`) with URL pattern `projects/{project}/global/crossSiteNetworks/{crossSiteNetwork}/wireGroups/{wireGroup}`.
  - Appended `WireGroup`, `WireGroups`, and associated request/helper messages to `dev/tools/controllerbuilder/generate-proto.sh`, following the established Compute v1 pattern (`CrossSiteNetwork`, `InstantSnapshotGroup`, `RolloutPlan`, `CompositeHealthCheck`).
- **Scaffolding & Identity**:
  - Configured `apis/compute/generate.sh` with `generate-types --prepopulate-resource` and `generate-identity --pattern ComputeWireGroup="projects/{project}/global/crossSiteNetworks/{crossSiteNetwork}/wireGroups/{wireGroup}"`.
  - Added `ComputeWireGroup` to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
  - Generated `ComputeWireGroup` types, deepcopy, CRD, identity, references, mapper, and judgement queue entries.
- **Verification**:
  - Added golden entries for `computewiregroups` to `tests/apichecks/testdata/exceptions/alpha-missingfields.txt`.
  - Verified `apis/compute/generate.sh` idempotency.
  - All tests in `apis/compute/...`, `pkg/controller/direct/compute/...`, `pkg/gcpurls/...`, and `tests/apichecks/...` passed cleanly.
### [2026-12-11] Greenfield: Prepopulate direct KRM types, identity, and judgement queue for ComputeInstanceSetting
- **Context**: Prepopulating direct KRM types, identity, and judgement queue for `ComputeInstanceSetting` (issue #17814) following Greenfield Step 1a (`prepopulate/SKILL.md`).
- **Proto & Client Support**:
  - `InstanceSettings` is defined in Compute v1 Discovery document and present in `cloud.google.com/go/compute/apiv1/computepb` (`InstanceSettingsServiceServer` with `Get` and `Patch`).
  - Added `InstanceSettings`, `InstanceSettingsMetadata`, request messages, and `InstanceSettingsService` to `dev/tools/controllerbuilder/generate-proto.sh`, following the established Compute v1 pattern.
  - Updated `dev/tools/controllerbuilder/pkg/commands/generatemapper/generatemappercommand.go` to exempt `InstanceSettingsMetadata` from being skipped by mapper generation.
- **Scaffolding & Identity**:
  - Configured `apis/compute/generate.sh` with `generate-types --prepopulate-resource` and `generate-identity --pattern ComputeInstanceSetting="projects/{project}/zones/{zone}/instanceSettings"`.
  - Added `ComputeInstanceSetting` to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
  - Generated `ComputeInstanceSetting` types, deepcopy, CRD, identity, references, mapper, and judgement queue entries.
- **Verification**:
  - Added golden entries for `computeinstancesettings` to `tests/apichecks/testdata/exceptions/alpha-missingfields.txt`.
  - Verified `apis/compute/generate.sh` idempotency.
  - All tests in `apis/compute/...`, `pkg/controller/direct/compute/...`, and `tests/apichecks/...` passed cleanly.

### [2026-12-11] Greenfield: Prepopulate direct KRM types, identity, and judgement queue for ComputeSnapshotSetting
- **Context**: Prepopulating direct KRM types, identity, and judgement queue for `ComputeSnapshotSetting` (issue #17807) following Greenfield Step 1a (`prepopulate/SKILL.md`).
- **Proto & Identity**:
  - `SnapshotSettings` is defined in Google Cloud Compute Engine v1 (`google.cloud.compute.v1`) and managed via the `SnapshotSettingsService` (`cloud.google.com/go/compute/apiv1.SnapshotSettingsClient`) with singleton URL pattern `projects/{project}/global/snapshotSettings`.
  - Added `--pattern ComputeSnapshotSetting="projects/{project}/global/snapshotSettings"` to `generate-identity` in `apis/compute/generate.sh`.
- **Scaffolding & Configuration**:
  - Configured `apis/compute/generate.sh` with `generate-types --prepopulate-resource` and `generate-identity`.
  - Added `ComputeSnapshotSetting` to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
  - Generated `ComputeSnapshotSetting` types, deepcopy, CRD, identity, references, mapper, and judgement queue entries.
- **Verification**:
  - Synchronized `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` for `computesnapshotsettings.compute.cnrm.cloud.google.com`.
  - Verified `apis/compute/generate.sh` idempotency.
  - Verified `dev/tasks/build-release-bundle` successfully excludes unverified `ComputeSnapshotSetting`.
  - All tests in `apis/compute/...`, `pkg/controller/direct/compute/...`, `pkg/gcpurls/...`, and `tests/apichecks/...` passed cleanly.

### [2026-12-12] Greenfield: Implement direct controller, E2E fixtures, and fuzzer for ComputeSnapshotSetting
- **Context**: Implementing Greenfield Step 2 direct controller, fuzzer, and E2E fixtures for `ComputeSnapshotSetting` (issue #17915).
- **Controller Implementation & Singleton Lifecycle**:
  - Generated controller and fuzzer using one-shot commands: `controllerbuilder generate-controller` and `generate-fuzzer` with `--service google.cloud.compute.v1`, `--api-version compute.cnrm.cloud.google.com/v1alpha1`, `--prepopulate-resource`, and `--resource ComputeSnapshotSetting:SnapshotSettings`.
  - Registered `ComputeSnapshotSetting` in `pkg/controller/resourceconfig/static_config.go` with `DefaultController: k8s.ReconcilerTypeDirect`.
  - `SnapshotSettings` is a singleton resource per GCP project located at `projects/{project}/global/snapshotSettings`. It is acquired via `Get` and updated via `Patch`. Compute Engine does not support a `Delete` RPC for `SnapshotSettings`.
  - Configured `Delete` to remove finalizers cleanly without deleting the underlying GCP resource. Added `ComputeSnapshotSetting` to `IsNonDeletable` in `pkg/test/httplogreport/fixture/loader.go`.
- **Fuzzer**:
  - Added `f.Unimplemented_NotYetTriaged(".access_location")` to `computesnapshotsetting_fuzzer.generated.go` because `AccessLocation` was omitted during types judgement (unsupported in API or output-only).
  - Round-trip fuzzer passed 200 iterations cleanly.
- **E2E Golden Recordings**:
  - Created `computesnapshotsetting-minimal` and `computesnapshotsetting-maximal` fixtures under `pkg/test/resourcefixture/testdata/basic/compute/v1alpha1/computesnapshotsetting/`.
  - Recorded golden HTTP logs (`_http.log`), reports (`_http_report.md`), golden objects, and audit probes against real GCP project `cnrm-barni-4`. All 7 lifecycle checks passed.
  - Updated `tests/apichecks/testdata/exceptions/alpha-missingfields.txt`.

### [2026-12-13] Greenfield: Prepopulate direct KRM types, identity, and judgement queue for ComputeInterconnect
- **Context**: Prepopulating direct KRM types, identity, and judgement queue for `ComputeInterconnect` (issue #18215) following Greenfield Step 1a (`prepopulate/SKILL.md`).
- **Proto & Identity**:
  - `Interconnect` is defined in Google Cloud Compute Engine v1 (`google.cloud.compute.v1`) and managed via `InterconnectsService` with global URL pattern `projects/{project}/global/interconnects/{interconnect}`.
  - Added `--pattern ComputeInterconnect="projects/{project}/global/interconnects/{interconnect}"` to `generate-identity` in `apis/compute/generate.sh`.
- **Scaffolding & Configuration**:
  - Removed stale legacy files (`computeinterconnect_identity.go`, `computeinterconnect_reference.go`, `computeinterconnect_identity_test.go`, and `computeinterconnect_mapper.go`) to allow deterministic controllerbuilder generation into `.generated.go` files and `mapper.generated.go`.
  - Configured `apis/compute/generate.sh` with `generate-types --prepopulate-resource` and `generate-identity`.
  - Added `ComputeInterconnect` to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
  - Generated `ComputeInterconnect` types, deepcopy, CRD, identity, references, mapper, and judgement queue entries.
- **Verification**:
  - Registered `computeinterconnects.compute.cnrm.cloud.google.com` in `knownInvalidCRDs` in `tests/apichecks/crds_test.go` due to empty parameterless proto message `InterconnectApplicationAwareInterconnectStrictPriorityPolicy` (`spec.applicationAwareInterconnect.strictPriorityPolicy`).
  - Synchronized `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` for `computeinterconnects.compute.cnrm.cloud.google.com`.
  - Verified `apis/compute/generate.sh` idempotency.
  - All tests in `apis/compute/...`, `pkg/controller/direct/compute/...`, and `tests/apichecks/...` passed cleanly.

### [2026-12-21] Greenfield: Implement direct controller, E2E fixtures, and fuzzer for ComputeGlobalFrontendSetting
- **Context**: Implementing Greenfield Step 2 direct controller, fuzzer, and real-GCP E2E fixtures for `ComputeGlobalFrontendSetting` (issue #17898).
- **Controller Implementation & Singleton Lifecycle**:
  - Generated direct controller and fuzzer with `controllerbuilder generate-controller` and `generate-fuzzer` for `ComputeGlobalFrontendSetting:GlobalFrontendSettings`.
  - Registered `ComputeGlobalFrontendSetting` in `pkg/controller/resourceconfig/static_config.go` with `DefaultController: k8s.ReconcilerTypeDirect`.
  - `GlobalFrontendSettings` is a project-level singleton resource in Compute Engine v1 (`projects/{project}/global/globalFrontendSettings`) managed via `GlobalFrontendSettingsClient` (`Get` and `Patch`). Compute Engine does not support a `Delete` RPC for `GlobalFrontendSettings`.
  - Configured `Delete` to remove finalizers cleanly without deleting the underlying GCP resource. Added `ComputeGlobalFrontendSetting` to `IsNonDeletable` in `pkg/test/httplogreport/fixture/loader.go` and added test coverage in `loader_test.go`.
  - Isolated mapper functions in `pkg/controller/direct/compute/computeglobalfrontendsetting_mapper.go` because the Go GAPIC protobuf type `computepb.GlobalFrontendSettings` omits the `Kind` field while discovery/KRM includes it, avoiding unnecessary churn in `mapper.generated.go`.
- **Fuzzer**:
  - `computeglobalfrontendsetting_fuzzer.generated.go` passes round-trip fuzzing for both Spec and Status cleanly.
- **E2E Golden Recordings**:
  - Created `computeglobalfrontendsetting-minimal` (acquires singleton with default `INDIVIDUAL` state) and `computeglobalfrontendsetting-maximal` (patches `bundleType` to `GLOBAL_FRONT_END` and updates back to `INDIVIDUAL`) fixtures under `pkg/test/resourcefixture/testdata/basic/compute/v1alpha1/computeglobalfrontendsetting/`.
  - Recorded golden HTTP logs (`_http.log`), reports (`_http_report.md`), golden objects, and audit probes against real GCP project `cnrm-barni-4`. All 7 lifecycle validation checks passed cleanly.
  - Synchronized `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` and `tests/e2e/testdata/fixtures-compute-list.txt`.




