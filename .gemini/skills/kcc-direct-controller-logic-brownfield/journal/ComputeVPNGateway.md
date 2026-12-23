# ComputeVPNGateway Direct Migration Journal

## Overview
Successfully implemented the direct controller for `ComputeVPNGateway` (brownfield migration from Terraform), with side-by-side verification and golden diffs.

## Learnings & Observations

### 1. Immutability of ComputeVPNGateway
- In GCP Compute Engine, VPN Gateways are immutable resources after creation (`stackType`, `network`, `region`, `description`, `vpnInterfaces`).
- The Terraform provider has no `Update` implementation (all fields have `ForceNew: true`).
- In the direct controller's `Update()` method, we compare the desired state with actual using `common.CompareBrownfieldSpec` and structured diff reporting. When no diffs are found, `status.selfLink` is refreshed. If diffs are detected, the controller reports the diff via `structuredreporting.ReportDiff` and returns a descriptive error indicating that `ComputeVPNGateway` is immutable.

### 2. URI Normalization and Region Handling
- GCP returns `actual.Region` as a full URL (e.g. `https://www.googleapis.com/compute/v1/projects/<proj>/regions/us-central1`), whereas KRM spec specifies region as the short name `us-central1`.
- In the `compareComputeVPNGateway` normalizer, `lastComponent(*pb.Region)` canonicalizes the region representation for comparison.
- `common.NormalizeManagedComputeURIs` canonicalizes network URLs (e.g. `projects/<proj>/global/networks/<net>` vs `https://www.googleapis.com/compute/v1/...`).

### 3. Server Defaults and VPN Interfaces
- On creation without explicit `vpnInterfaces` or `stackType`, GCP provisions default VPN interfaces (e.g., interface 0 and 1) and defaults `stackType` to `IPV4_ONLY`.
- Setting `desired.StackType = direct.LazyPtr("IPV4_ONLY")` on creation if unspecified prevents subtle payload differences.
- `common.CompareBrownfieldSpec` merges server-defaulted unset fields so re-reconciliation remains a steady-state zero-write operation.
