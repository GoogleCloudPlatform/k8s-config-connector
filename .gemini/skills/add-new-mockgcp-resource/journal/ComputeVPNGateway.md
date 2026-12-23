# ComputeVPNGateway MockGCP Alignment Journal

- **Date:** December 22, 2026
- **Resource Kind:** `ComputeVPNGateway`
- **GCP Resource:** `compute.vpnGateways`

## Overview

A basic mock implementation for `ComputeVPNGateway` already existed in `mockgcp/mockcompute/vpngatewayv1.go`. However, it used generic global LROs, did not populate defaults, and differed from real GCP behavior.

## Discrepancies and Findings

1. **Ratcheting Exclusion**: `ComputeVPNGateway` was listed in `tests/e2e/ratcheting.go` and excluded from re-reconciliation testing. It was removed from exclusions to ensure full reconciliation and re-reconciliation testing.
2. **LRO Structure and Operation Types**:
   - MockGCP was using `s.newLRO(ctx, name.Project.ID)`, which returned a global operation without `targetId`, `targetLink`, or `operationType`.
   - Real GCP returns regional operations (`startRegionalLRO`) with `operationType: "compute.vpnGateways.insert"`, `operationType: "compute.vpnGateways.delete"`, and `operationType: "compute.vpnGateways.setLabels"`.
   - Without `targetLink` and `targetId` on the operation, the test framework's normalizer could not replace resource names with the `${vpnGatewayID}` placeholder.
3. **Canonical Regional URL & Defaults**:
   - Clients (like Terraform provider) send `projects/${projectId}/global/regions/us-central1`. Real GCP returns the canonical region URI (`https://www.googleapis.com/compute/v1/projects/${projectId}/regions/us-central1`).
   - Real GCP sets default `gatewayIpVersion: "IPV4"`, `stackType: "IPV4_ONLY"`, and `labelFingerprint`.
   - Real GCP automatically creates two interfaces (`vpnInterfaces` 0 and 1) with allocated IP addresses.
4. **404 Error Format**:
   - Real GCP returns `The resource 'projects/{project}/regions/{region}/vpnGateways/{name}' was not found`.
5. **Normalizer Updates**:
   - Normalized `vpnInterfaces[].ipAddress` to `"8.8.8.8"`.
   - Deleted external `peerings` from the `default` network in `cleanComputeResource` to prevent non-deterministic tenant project IDs and timestamps from shared test environments leaking into golden logs.

## Solution

1. Removed `ComputeVPNGateway` from `tests/e2e/ratcheting.go`.
2. Updated `mockgcp/mockcompute/normalize.go` to normalize `stateDetails`, `ipAddress`, and delete `peerings` from placeholder/default networks.
3. Updated `mockgcp/mockcompute/vpngatewayv1.go`:
   - Used `startRegionalLRO` for `Insert`, `Delete`, and `SetLabels`.
   - Added `populateDefaults` to set `gatewayIpVersion`, `stackType`, `labelFingerprint`, canonical `region` and `network` links, and default `vpnInterfaces`.
   - Returned `The resource '%s' was not found` for 404 Not Found errors.
4. Recorded real GCP baseline logs and aligned mock logs with zero diffs.

## Validation

- `hack/record-gcp "fixtures/^computevpngateway$"` passed against real GCP project `cnrm-barni-4`.
- `hack/compare-mock "fixtures/^computevpngateway$"` passed cleanly.
- `go test -v ./pkg/test/resourcefixture -run 'TestGoldenLogAlignment/compute/v1beta1/computevpngateway'` passed cleanly.
