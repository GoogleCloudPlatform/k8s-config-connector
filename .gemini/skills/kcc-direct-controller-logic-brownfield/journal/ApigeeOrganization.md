# ApigeeOrganization Migration Journal

## Overview
Migrated `ApigeeOrganization` from the legacy DCL reconciler to the `direct` reconciler architecture.

## Key Observations and Decisions
1. **API Client & Endpoints:**
   - Uses `google.golang.org/api/apigee/v1` (`OrganizationsService`).
   - Creation uses `POST https://apigee.googleapis.com/v1/organizations?parent=projects/{projectID}` which returns an LRO.
   - Polling uses `WaitForApigeeOp` with `OrganizationsOperationsService.Get`.
   - Update uses `PUT https://apigee.googleapis.com/v1/organizations/{name}`.
   - Deletion uses `DELETE https://apigee.googleapis.com/v1/organizations/{name}` which returns an LRO.

2. **Lifecycle & Reconciliation Mechanics:**
   - `ApigeeOrganization` follows the service-generated resource ID pattern (Rule 1-4).
   - `Find`: Pre-check guard verifies that `a.id.ResourceID != ""` before issuing a GET request.
   - `Create`: Leaves `apiObj.Name` empty so that the GCP service generates the organization name based on `parent`. Resolves `projectRef` and ensures that the referenced `Project` and `ComputeNetwork` (if referenced by name) are ready before issuing the create call.
   - On successful create, sets `spec.resourceID` via `createOp.SetSpecResourceID(ctx, orgID)` and populates `status.externalRef`.
   - `Update`: Diffs `description`, `displayName`, `properties`, and `authorizedNetworkRef`. If no diffs exist, skips the PUT API call while updating `status.externalRef` to support 0-write steady-state re-reconciliation and takeover.

3. **Status & Schema Parity:**
   - Handled `caCertificate` base64 encoding/decoding symmetry to match KRM byte slice representation and golden file output (`caCertificate: TFMwdC4uLg==`).
   - Preserved all status fields (`billingType`, `createdAt`, `environments`, `expiresAt`, `lastModifiedAt`, `projectId`, `state`, `subscriptionType`).
   - Implemented `Export` and `AdapterForURL` adhering to `ApigeeOrganizationIdentityFormat`.

4. **Brownfield Dual-Testing Alignment:**
   - Updated `pkg/controller/resourceconfig/static_config.go` to add `k8s.ReconcilerTypeDirect` to `SupportedControllers` while retaining `DefaultController: k8s.ReconcilerTypeDCL`.
   - Generated dual-controller golden files (`_final_object_old_controller.golden.yaml`, `_http_old_controller_mock.log`, `_http_mock.diff`, `_final_object.diff`).
   - Verified that both legacy and direct controllers pass mock testing (`TestAllInSeries`) and takeover/migration testing (`TestMigrationToDirect`).
