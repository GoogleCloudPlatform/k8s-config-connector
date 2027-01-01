# ComputeTargetVPNGateway Identity and Reference Journal

## Observations & Learnings

- **Regional Resource Scope:** `ComputeTargetVPNGateway` is a regional compute resource in GCP, represented by the URL pattern `projects/{project}/regions/{region}/targetVpnGateways/{targetVpnGateway}`.
- **Spec Structure:** `ComputeTargetVPNGatewaySpec.Region` is a `*string` pointer, resolved safely with `common.ValueOf(obj.Spec.Region)`.
- **Status Cross-Check:** As standard across Compute resources, `status.selfLink` is used to cross-check spec identity against actual GCP identity and avoid identity mutation drift.
- **Reference Implementation:** Implemented `ComputeTargetVPNGatewayRef` in `apis/compute/v1beta1/computetargetvpngateway_reference.go`, implementing `refs.Ref` and registering with `refs.Register`. In `Normalize`, the fallback strictly returns `""` when `status.selfLink` is absent so that unready referenced resources bubble up a `ReferenceNotReadyError` rather than prematurely deriving the identity from spec. Preserved legacy `ComputeTargetVPNGatewayRef` in `apis/refs/v1beta1/computerefs.go` for backwards compatibility with existing consumers.
- **Golden Identity Fixtures:** Updated the golden `_identities.yaml` fixtures for `computetargetvpngateway`, `computeforwardingrule`, and `computevpntunnel` via `WRITE_GOLDEN_OUTPUT=1 go test ./pkg/cli/powertools/cais/...`.
