### [2026-11-28] IAPTunnelDestGroup Judgement Queue Triage and Greenfield Type Finalization
- **Context**: Greenfield Step 1b (types-judgement) triage and type finalization for `IAPTunnelDestGroup`.
- **Resource Details**:
  - Proto: `google.cloud.iap.v1.TunnelDestGroup`
  - Pattern: `projects/{project}/iap_tunnel/locations/{location}/destGroups/{dest_group}`
  - RPC: `CreateTunnelDestGroup` specifies `tunnel_dest_group_id` as required (client-specified resource ID).
  - Output fields: Proto has no server-assigned output-only fields beyond `name` (which maps to identity / `externalRef` / `resourceID`). `ObservedState` is genuinely empty and omitted.
- **Parent/Hierarchy**:
  - The resource is project- and location-parented with literal intermediate path `iap_tunnel`.
  - Replaced separate `projectRef` and `location` with inlined `*parent.ProjectAndLocationRef`.
- **Impact**: Clean KRM schema with immutable location validation rule, full round-trip mapping and fuzz testing support.

### [2026-11-28] IAPTunnelDestGroup Direct Controller, E2E Fixtures, and Fuzzer
- **Context**: Greenfield Step 2 implementation of direct controller, round-trip fuzzer, and minimal/maximal E2E fixtures for `IAPTunnelDestGroup`.
- **Controller Details**:
  - Direct controller uses GAPIC REST client `NewIdentityAwareProxyAdminRESTClient`.
  - Added `common.NormalizeGreenfieldReferences(ctx, reader, obj, nil)` in `AdapterForObject`.
  - Create and Update RPCs are synchronous (no LRO). Update sends `updateMask` via `common.CompareGreenfieldSpec`.
- **E2E Fixtures**:
  - Recorded both `iaptunneldestgroup-minimal` and `iaptunneldestgroup-maximal` against real GCP using `RECORD_AUDIT_PROBE=1 ./hack/record-gcp`.
  - Minimal covers required fields with CIDR updates; maximal tests both CIDRs and FQDNs.
  - Both fixtures passed all 7 automated HTTP log validation checks and generated authentic `_audit_probe.log`.

