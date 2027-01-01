# TPU Journal

### [2027-01-01] Greenfield Types & Judgement Queue Triage for TPUQueuedResource
- **Context**: Triaged `apis/tpu/judgement_queue.yaml` and finalized direct KRM types, identity, references, and CRD for `TPUQueuedResource` (proto `google.cloud.tpu.v2.QueuedResource` under issue #20261).
- **Parent & Location**: `QueuedResource` is a zonal/regional project-parented resource (`projects/{project}/locations/{location}/queuedResources/{id}`). Inlined `*parent.ProjectAndLocationRef` in `TPUQueuedResourceSpec`, replacing separate `ProjectRef` and `Location` fields.
- **Identity**: Confirmed `CreateQueuedResourceRequest` has `queued_resource_id` parameter allowing client-specified ID; implements `identity.IdentityV2`.
- **References**:
  - Converted `reservationName` string to `ReservationRef *computev1beta1.ComputeReservationRef`.
  - Confirmed `NetworkConfig.NetworkRef` and `SubnetworkRef` are already modeled.
  - Confirmed `ServiceAccount.ServiceAccountRef` is already modeled on `ServiceAccount`.
  - Added entry in `tests/apichecks/testdata/exceptions/refs_deferred.txt` for `.spec.tpu.nodeSpec[].node.serviceAccount` as it is a nested struct `ServiceAccount` containing `serviceAccountRef` (*refs.IAMServiceAccountRef) and `scope`.
  - Confirmed `nodeID` in `nodeSpec` is a local identifier string for the single node request, not a reference.
  - Confirmed `nodeSpec.parent` referencing `locations.googleapis.com/Location` is kept as string as Location is not a managed KCC resource.
- **Fuzzer & Mappers**: Regenerated fuzzer via `generate-fuzzer` and verified round-trip fuzzer passes cleanly with `FOCUS=TPUQueuedResource`.
- **Validation**: Regenerated CRD manifests and deepcopy via `./apis/tpu/generate.sh`. Verified all unit tests, `TestTPUQueuedResourceIdentity_Conformance`, `TestFocusedMappers`, and `tests/apichecks` pass cleanly.
