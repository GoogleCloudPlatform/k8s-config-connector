### [2026-05-12] NetworkConnectivityRegionalEndpoint lack of mutable fields
- **Context**: Implementing `NetworkConnectivityRegionalEndpoint` using direct controller pattern.
- **Problem**: The GCP API definition for `RegionalEndpoint` specifies no input fields other than the resource ID and parent URI. `Update`/`Patch` operations are completely omitted from the API surface.
- **Solution**: The `Update()` method in the direct controller adapter was simplified to skip any GCP API `Patch` calls since no such method exists and no fields can be updated. It just updates the status observed state.
- **Impact**: Future agents working on networkconnectivity or similar singleton-like resources should be aware that missing `Patch` or mutable fields in the API definition necessitates an `Update()` method that only performs status updates.

### [2026-07-23] Services map field in MulticloudDataTransferConfig ObsState
- **Context**: Implementing `NetworkConnectivityMulticloudDataTransferConfig` types, identity, and mapping.
- **Problem**: The GCP API definition for `MulticloudDataTransferConfig` has a map field `services` which maps service names to `StateTimeline` nested messages. This resulted in undefined `Services_FromProto` and `Services_ToProto` helper functions in `mapper.generated.go`.
- **Solution**: Hand-wrote `Services_FromProto`, `Services_ToProto`, `StateMetadata_FromProto`, and `StateMetadata_ToProto` mapping helper functions at the end of `mapper.go`.
- **Impact**: Map fields pointing to nested messages often require manually implemented mapper helpers in `mapper.go` to avoid compilation/vet errors due to undefined generated symbols.

### [2026-09-25] NetworkConnectivityTransport mutable fields and defaulting
- **Context**: Implementing `NetworkConnectivityTransport` direct controller and recording E2E fixtures against real GCP.
- **Problem**:
  1. GCP server returns `bandwidth can only be updated for ACTIVE transports` when attempting to patch `bandwidth` while the transport is in `PENDING_KEY` state.
  2. GCP server defaults `stack_type` to `IPV4_ONLY` if unspecified in spec.
  3. `generatedActivationKey` (provider key) and `peeringNetwork` (generated VPC peering URI) are volatile server-generated values.
- **Solution**:
  1. In E2E update tests, updated `description` and `labels` rather than `bandwidth`.
  2. Populated default `StackType = "IPV4_ONLY"` in `populateDefaults` inside `compareTransport`.
  3. Normalized `generatedActivationKey` and `peeringNetwork` in `mockgcp/mocknetworkconnectivity/normalize.go` and `tests/e2e/normalize.go`.
- **Impact**: When testing or updating transports, only mutable fields valid in `PENDING_KEY` state (`description`, `labels`) can be modified prior to provider activation. Defaulted fields like `stackType` must be aligned in `compareTransport`.

### [2026-11-03] NetworkConnectivityDestination parent hierarchy and etag
- **Context**: Triaging judgement queue and finalizing KRM types and identity for NetworkConnectivityDestination.
- **Problem**: NetworkConnectivityDestination is a child resource of MulticloudDataTransferConfig (`projects/{project}/locations/{location}/multicloudDataTransferConfigs/{multicloud_data_transfer_config}/destinations/{destination}`). It had an untriaged queue entry with `parent-ref-not-modelled`, `etag-in-spec`, and `location-or-parent-ref`.
- **Solution**:
  1. Added `NetworkConnectivityMulticloudDataTransferConfig` to `generate-identity` in `generate.sh` to generate `NetworkConnectivityMulticloudDataTransferConfigRef`.
  2. Modelled `spec.parentRef *NetworkConnectivityMulticloudDataTransferConfigRef` with CEL immutability (`self == oldSelf`), removing `projectRef` and `location` per the single-parent rule.
  3. Moved concurrency-control field `etag` to `status.observedState`, and removed top-level `labels` from `spec`.
- **Impact**: All child resources under `MulticloudDataTransferConfig` can reuse `NetworkConnectivityMulticloudDataTransferConfigRef` as `spec.parentRef`.

### [2026-11-04] NetworkConnectivityDestination endpoint requirements and single active config constraint
- **Context**: Implementing `NetworkConnectivityDestination` direct controller, fuzzer, and recording E2E fixtures against real GCP.
- **Problem**:
  1. GCP server returns error `endpoint asn:65001 csp:"AWS" is invalid` when using generic ASN or capitalized CSP names.
  2. GCP project allows only one active `MulticloudDataTransferConfig` at a time per project (`project ... already has an active multicloud data transfer config`).
- **Solution**:
  1. Configured endpoint in E2E fixtures with `csp: "aws"` (lowercase) and valid AWS ASN `16509` and RFC 5737 test prefix `203.0.113.0/24`.
  2. Ensure lingering `MulticloudDataTransferConfig` resources from interrupted tests are deleted before recording new tests.
- **Impact**: Fixtures testing `NetworkConnectivityDestination` must use lowercase CSP identifiers (e.g. `aws`) and valid CSP ASNs (e.g. `16509`), and ensure clean tear-down of parent `MulticloudDataTransferConfig`.

### [2026-11-28] NetworkConnectivityPolicyBasedRoute types, identity, and reference finalization
- **Context**: Triaging judgement queue and finalizing KRM types, identity, and controller/fuzzer for `NetworkConnectivityPolicyBasedRoute`.
- **Problem**:
  1. `NetworkConnectivityPolicyBasedRoute` is a global resource (`projects/{project}/locations/global/policyBasedRoutes/{policy_based_route}`) with a multi-pattern warning in judgement queue due to PascalCase vs camelCase collection naming in the proto.
  2. The proto defined `network` as an authoritative proto reference to `compute.googleapis.com/Network`.
  3. `interconnectAttachment.region` had a `location-or-parent-ref` queue warning.
  4. The doc link in the guess comment pointed to `.../PolicyBasedRoutes` instead of `.../policyBasedRoutes`.
- **Solution**:
  1. Verified identity template `projects/{projectsid}/locations/global/policyBasedRoutes/{policybasedroutesid}` matches CAI and REST API. Kept `ProjectRef` as the root parent without `Location` field since location is fixed to `global`.
  2. Converted `spec.network` to `spec.networkRef (*computerefs.ComputeNetworkRef)`.
  3. Kept `interconnectAttachment.region` as a plain string because it accepts GCP region names or the literal string `all`.
  4. Preserved `spec.labels` (greenfield direct resources preserve proto `labels` in `spec.labels` rather than stripping them).
  5. Updated doc URL to `https://cloud.google.com/network-connectivity/docs/reference/networkconnectivity/rest/v1/projects.locations.global.policyBasedRoutes`.
  6. Isolated mapper functions in `networkconnectivitypolicybasedroute_mapper.go` instead of dumping them into `destination_mapper.go`, and regenerated controller and fuzzer.
- **Impact**: Clean alignment of types, mappers, fuzzer, and controller for PolicyBasedRoute.

### [2026-11-28] NetworkConnectivityServiceConnectionToken types, parent, references, and mapper isolation
- **Context**: Triaging judgement queue and finalizing KRM types and identity for NetworkConnectivityServiceConnectionToken.
- **Problem**:
  1. `NetworkConnectivityServiceConnectionToken` had open queue entries: `untriaged-bulk-generation`, `etag-in-spec`, `location-or-parent-ref`, and `authoritative-proto-reference` for `.spec.network`.
  2. Pre-existing mapper functions for ServiceConnectionToken were placed inside `networkconnectivitydestination_mapper.go`.
- **Solution**:
  1. Replaced separate `ProjectRef` and `Location` with inlined `*parent.ProjectAndLocationRef`.
  2. Converted `.network` to `NetworkRef *computerefs.ComputeNetworkRef` using `apis/compute/refs`.
  3. Moved `etag` from `spec` to `status.observedState`, and preserved `spec.labels` as required for greenfield direct resources.
  4. Moved and updated mapper functions into dedicated `networkconnectivityserviceconnectiontoken_mapper.go` adhering to `TestDirectResourceFileNaming`, and regenerated controller and fuzzer.
- **Impact**: Clean isolation of mappers per kind for networkconnectivity direct controllers, and standard regional project-parented resource modeling.

### [2026-11-28] NetworkConnectivityPolicyBasedRoute direct controller, fuzzer, and real-GCP E2E fixtures
- **Context**: Greenfield Step 2 implementation of direct controller, fuzzer, and E2E fixtures for `NetworkConnectivityPolicyBasedRoute`.
- **Problem**:
  1. `PolicyBasedRoute` is an immutable resource in GCP (there is no `UpdatePolicyBasedRoute` RPC method in the API).
  2. The generated fuzzer had marked `next_hop_ilb_ip` and `next_hop_other_routes` as `Unimplemented_NotYetTriaged`, even though both are supported and mapped in KRM.
  3. Real GCP API requires either `nextHopIlbIp` or `nextHopOtherRoutes` upon creation (`next_hop empty or next_hop type not supported`).
- **Solution**:
  1. In `networkconnectivitypolicybasedroute_controller.go`, `Update` detects diffs using `common.CompareGreenfieldSpec` and errors with an immutability message if spec changed, while updating status with observed state on no-op reconciles without an update RPC. Omitted `update.yaml` from test fixtures as the resource is immutable.
  2. Updated `networkconnectivitypolicybasedroute_fuzzer.generated.go` to test round-tripping for `.next_hop_ilb_ip` and `.next_hop_other_routes` via `f.SpecField`.
  3. Set `nextHopOtherRoutes: DEFAULT_ROUTING` in minimal and maximal fixtures, which avoids requiring an external L4 ILB infrastructure during testing. Recorded fixtures against real GCP.
- **Impact**: Round-trip fuzzing covers all mapped spec fields, and E2E fixtures verify creation and deletion against real GCP.

### [2026-11-29] NetworkConnectivityServiceConnectionToken direct controller, immutable resource, and real GCP E2E fixtures
- **Context**: Implementing Greenfield direct controller, fuzzer, and recording real GCP E2E fixtures for `NetworkConnectivityServiceConnectionToken`.
- **Problem**:
  1. `CrossNetworkAutomationClient` in GAPIC `cloud.google.com/go/networkconnectivity/apiv1` does not have REST client variants (`NewCrossNetworkAutomationRESTClient` does not exist), requiring `m.config.GRPCClientOptions()`.
  2. `ServiceConnectionToken` is an immutable resource in GCP (no `UpdateServiceConnectionToken` RPC exists in the API).
- **Solution**:
  1. Kept the GAPIC gRPC client via `NewCrossNetworkAutomationClient` with `m.config.GRPCClientOptions()`.
  2. Reconciler `Update()` checks for diffs using `common.CompareGreenfieldSpec` and fails on any spec changes while updating status on no-op reconciliations.
  3. Omitted `update.yaml` in both minimal and maximal fixtures per the greenfield skill rules for immutable resources without Update RPCs.
  4. Verified minimal fixture with only required `location` and `projectRef`, and maximal fixture with `description`, `labels`, and `networkRef` referencing a `ComputeNetwork` dependency.
  5. Recorded golden logs and objects against real GCP in `cnrm-barni-4`, passing all 7/7 lifecycle checks and re-reconciliation testing.
- **Impact**: Direct controller and authentic golden fixtures for NetworkConnectivityServiceConnectionToken are verified and ready for MockGCP alignment in Step 3.

### [2026-11-29] NetworkConnectivityServiceConnectionToken MockGCP implementation and log alignment
- **Context**: Implementing Phase 3 (MockGCP and Alignment) for `NetworkConnectivityServiceConnectionToken`.
- **Problem**:
  1. `NetworkConnectivityServiceConnectionToken` direct controller calls GCP via GAPIC gRPC `CrossNetworkAutomationClient` while REST HTTP is used for audit probing.
  2. The mock server needed to support both `networkconnectivitypb.CrossNetworkAutomationServiceServer` (gRPC) and `pb.ProjectsLocationsServiceConnectionTokensServerServer` (HTTP REST).
  3. `mocknetworkconnectivity/normalize.go` originally filtered URLs on `strings.Contains(url, "networkconnectivity.googleapis.com")`, which bypassed gRPC request paths like `/google.cloud.networkconnectivity.v1...` and `/google.longrunning.Operations/GetOperation`.
  4. Real GCP omits `labels` in the LRO creation response, and server-generates `expireTime` (~48h from creation).
- **Solution**:
  1. Implemented `serviceConnectionTokensServer` in `mockgcp/mocknetworkconnectivity/serviceconnectiontokens.go` implementing both gRPC and HTTP gateway interfaces, backed by in-memory protobuf storage.
  2. Set `expireTime` to 48 hours in future on create and added `.expireTime` and `.response.expireTime` to `ConfigureVisitor` timestamp replacement.
  3. Expanded `ConfigureVisitor` URL filter in `normalize.go` to accept `google.cloud.networkconnectivity` and `google.longrunning.Operations/GetOperation` URLs, enabling LRO `labels` removal for networkconnectivity operations.
  4. Added `NetworkConnectivityServiceConnectionToken` to `config/tests/samples/create/harness.go` under mock-supported GroupKinds.
  5. Verified zero discrepancies between `_http.log` and `_http_mock.log` across minimal and maximal test fixtures, passing all e2e fixtures tests with re-reconciliation enabled.
- **Impact**: Full behavioral simulation and golden log alignment for `NetworkConnectivityServiceConnectionToken` in MockGCP.

### [2026-12-10] NetworkConnectivityServiceClass prepopulate types and identity
- **Context**: Prepopulating direct KRM types, identity, and judgement queue for Greenfield resource `NetworkConnectivityServiceClass`.
- **Problem**: Prepopulating `NetworkConnectivityServiceClass` requires deterministic scaffolding via `controllerbuilder generate-types` and `generate-identity` with `--prepopulate-resource`, registering `NetworkConnectivityServiceClass` in `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`, and recording missing field / spec etag exceptions in `tests/apichecks`.
- **Solution**:
  1. Updated `apis/networkconnectivity/generate.sh` to include `NetworkConnectivityServiceClass:ServiceClass` in alphabetical order in `generate-types` and `generate-identity`.
  2. Executed `apis/networkconnectivity/generate.sh` to generate `networkconnectivityserviceclass_types.go`, identity, reference, tests, CRD, and updated `judgement_queue.yaml` with open `untriaged-bulk-generation` entry.
  3. Added `NetworkConnectivityServiceClass` in alphabetical order to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
  4. Updated apichecks golden exceptions (`alpha-missingfields.txt` and `spec_dislike_etag.txt`).
- **Impact**: Initial KRM types, identity, reference, and judgement queue are prepopulated for Step 1b triage.

### [2026-12-10] NetworkConnectivityGroup prepopulation
- **Context**: Prepopulating direct KRM types, identity, and judgement queue for `NetworkConnectivityGroup`.
- **Details**:
  1. Added `NetworkConnectivityGroup:Group` to `generate-types` and `generate-identity` in `apis/networkconnectivity/generate.sh`.
  2. Generated `networkconnectivitygroup_types.go`, identity, reference, and CRD for `NetworkConnectivityGroup`.
  3. Added `NetworkConnectivityGroup` to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
  4. Updated `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` via `WRITE_GOLDEN_OUTPUT=1 go test ./tests/apichecks/...`.

### [2026-12-10] NetworkConnectivityServiceClass types, identity, and judgement queue triage
- **Context**: Triaging judgement queue and finalizing KRM types and identity for Greenfield resource `NetworkConnectivityServiceClass`.
- **Problem**:
  1. `NetworkConnectivityServiceClass` had open judgement entries: `untriaged-bulk-generation`, `identity-root-unknown`, `etag-in-spec`, and `location-or-parent-ref`.
  2. `NetworkConnectivityServiceClass` is a regional project-parented resource with pattern `projects/{project}/locations/{location}/serviceClasses/{service_class}`.
- **Solution**:
  1. Replaced separate `ProjectRef` and `Location` with inlined `*parent.ProjectAndLocationRef`.
  2. Moved `etag` from `spec` to `status.observedState`.
  3. Preserved `spec.labels` as required for greenfield direct resources.
  4. Ran `apis/networkconnectivity/generate.sh` to regenerate identity, CRDs, and deepcopy implementations.
  5. Resolved all judgement queue entries in `apis/networkconnectivity/judgement_queue.yaml`.
  6. Re-recorded apichecks golden exceptions (`alpha-missingfields.txt` and `spec_dislike_etag.txt`), removing `spec.etag` entries.
- **Impact**: Clean direct KRM types, identity, reference, and triaged judgement queue for `NetworkConnectivityServiceClass`, ready for Step 2 controller implementation.

### [2026-12-10] NetworkConnectivityGroup judgement queue triage and identity finalization
- **Context**: Triaging judgement queue and finalizing direct KRM types, identity, and reference for `NetworkConnectivityGroup`.
- **Problem**:
  1. `NetworkConnectivityGroup` is a child resource of `NetworkConnectivityHub` (`projects/{project}/locations/global/hubs/{hub}/groups/{group}`).
  2. `NetworkConnectivityHub` is an existing DCL resource (`pkg/clients/generated/apis/networkconnectivity/v1beta1`) and had no identity or reference types in `apis/networkconnectivity/v1alpha1`.
  3. `NetworkConnectivityGroup` had open entries in `judgement_queue.yaml` for `untriaged-bulk-generation`, `identity-root-unknown`, and `parent-ref-not-modelled`.
- **Solution**:
  1. Created handwritten `NetworkConnectivityHubIdentity` and `NetworkConnectivityHubRef` in `apis/networkconnectivity/v1alpha1/networkconnectivityhub_{identity,reference}.go` with conformance tests in `networkconnectivityhub_identity_test.go`.
  2. Modelled `spec.parentRef *NetworkConnectivityHubRef` with CEL immutability (`self == oldSelf`) and `+required`, removing `projectRef` per the single-parent rule.
  3. Preserved `spec.labels` as required for greenfield direct resources matching the underlying proto `labels` field.
  4. Ran `apis/networkconnectivity/generate.sh` to regenerate `networkconnectivitygroup_identity.generated.go`, deepcopy functions, and CRD.
  5. Marked all `NetworkConnectivityGroup` entries in `judgement_queue.yaml` as resolved (`resolution: edited`).
  6. Updated `tests/apichecks/testdata/exceptions/alpha-missingfields.txt`.
- **Impact**: Clean single-parent hierarchy modeling for `NetworkConnectivityGroup` under `NetworkConnectivityHub`, with all identity, reference, and CRD validations passing.

### [2026-12-11] NetworkConnectivityGroup direct controller, fuzzer, updateMask subfield path, and real GCP E2E fixtures
- **Context**: Greenfield Step 2 implementation of direct controller, fuzzer, and real-GCP E2E fixtures for `NetworkConnectivityGroup`.
- **Problem**:
  1. `NetworkConnectivityGroup` represents a group (e.g. `default`) on a `NetworkConnectivityHub`. Groups are automatically provisioned by GCP upon Hub creation. GCP API provides only `GetGroup`, `ListGroups`, and `UpdateGroup` RPCs, with no `CreateGroup` or `DeleteGroup` RPCs.
  2. Because there is no `DeleteGroup` RPC, `Delete()` removes the finalizer without calling GCP, which originally caused the test runner's HTTP log validator to fail V4 (missing DELETE RPC).
  3. When modifying `autoAccept`, `common.CompareGreenfieldSpec` generates top-level field path `autoAccept` in `updateMask.Paths`. GCP API rejects top-level `auto_accept` with `InvalidArgument: Changing field "auto_accept" is not allowed; did you mean "auto_accept.auto_accept_projects"?`.
  4. Multi-resource mappers in `pkg/controller/direct/networkconnectivity/` required isolating `NetworkConnectivityGroup` mappers in `networkconnectivitygroup_mapper.go` to avoid overwriting existing mockgcp mappers in `mapper.generated.go`.
- **Solution**:
  1. Implemented direct controller where `Create()` and `Update()` call `UpdateGroup`, populating `status.observedState` from the LRO response. `Delete()` cleanly removes finalizers without deleting the GCP resource.
  2. Isolated mapper functions in `pkg/controller/direct/networkconnectivity/networkconnectivitygroup_mapper.go` and generated round-trip fuzzer in `networkconnectivitygroup_fuzzer.generated.go`.
  3. Rewrote `auto_accept` / `autoAccept` in `updateMask.Paths` to `auto_accept.auto_accept_projects` in `Update()`.
  4. Registered `NetworkConnectivityGroup` as non-deletable in `pkg/test/httplogreport/fixture/loader.go` and added test case in `loader_test.go`.
  5. Created minimal and maximal fixtures with `dependencies.yaml` provisioning parent `NetworkConnectivityHub` and `spec.resourceID: default`. Recorded fixtures against real GCP in `cnrm-barni-4`, passing all 7/7 HTTP log validation checks and re-reconciliation testing.
- **Impact**: Direct controller, fuzzer, and authentic golden logs for `NetworkConnectivityGroup` verified against real GCP and ready for Phase 3 MockGCP alignment.

### [2026-12-11] NetworkConnectivityServiceClass lack of Create RPC in GCP API
- **Context**: Greenfield Step 2 implementation of direct controller and fuzzer for `NetworkConnectivityServiceClass`.
- **Problem**:
  1. The GCP API (`google.cloud.networkconnectivity.v1`) and GAPIC SDK provide `ListServiceClasses`, `GetServiceClass`, `UpdateServiceClass`, and `DeleteServiceClass`, but no `CreateServiceClass` RPC (public REST create method returns 404 Method not found).
  2. Service classes in GCP are provisioned out-of-band by service producers or Google rather than dynamically created via public API.
- **Solution**:
  1. Implemented direct controller with `Create` returning an error (`create not supported for ...`) matching other acquisition-only/unactuated resources (such as `DataplexEnvironment` and `DataplexContent`).
  2. Implemented `Find`, `Update`, `Delete`, and `Export` to allow managing existing ServiceClass resources.
  3. Isolated mapper functions in `networkconnectivityserviceclass_mapper.go` and verified round-trip fuzzing with `networkconnectivityserviceclass_fuzzer.generated.go`.
  4. Registered direct reconciler in `static_config.go`. `NetworkConnectivityServiceClass` remains on `BLOCKED_KINDS` until MockGCP and release steps.
  5. In `Export()`, populated `ProjectAndLocationRef` from `a.id` and used `a.id.ServiceClass` for the exported Kubernetes resource name.
  6. Because the resource lacks a Create RPC, removed dummy basic test fixtures from `pkg/test/resourcefixture/testdata/basic/networkconnectivity/v1alpha1/networkconnectivityserviceclass/` and retained missing-field exceptions in `alpha-missingfields.txt` (consistent with `DataplexEnvironment`).
- **Impact**: Full direct controller and fuzzer coverage for ServiceClass while accurately reflecting GCP API lifecycle capabilities.
