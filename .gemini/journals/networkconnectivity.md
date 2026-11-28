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
