# IAMWorkforcePool Direct Controller Journal

## Overview
Migrated `IAMWorkforcePool` (`iam.cnrm.cloud.google.com/v1beta1`) from the legacy DCL-based reconciler to the `direct` reconciler architecture.

## Implementation Details
1. **Controller Architecture:**
   - Implemented `IAMWorkforcePoolAdapter` and registered model with `registry.RegisterModel(krm.IAMWorkforcePoolGVK, NewIAMWorkforcePoolModel)`.
   - Used official Google Cloud IAM REST client (`google.golang.org/api/iam/v1`) via `api.NewService`.
   - Handled long-running operations via `api.NewLocationsWorkforcePoolsOperationsService` and `common.WaitForDoneOrTimeout`.
   - Used `diffs.GoogleAPI.Diff` with `mappers.OnlySpecFields` to compare actual vs desired spec fields.
   - Used `structuredreporting.ReportDiff` to report updates before executing `Locations.WorkforcePools.Patch`.
   - Always populated `status.ExternalRef` and `status.SelfLink` on both create and update success paths (including no-op update paths).
   - Added `k8s.ReconcilerTypeDirect` to `SupportedControllers` in `pkg/controller/resourceconfig/static_config.go` while keeping `k8s.ReconcilerTypeDCL` as `DefaultController`.

2. **Real GCP Recording:**
   - Ran `hack/record-gcp pkg/test/resourcefixture/testdata/basic/iam/v1beta1/iamworkforcepool` against live GCP (`cnrm-barni-4`, Organization `128653134652`).
   - Verified that direct controller executed and successfully reconciled create, update, re-reconciliation, and deletion.
   - Golden HTTP logs and audit probes were recorded and committed.

3. **Diff Analysis:**
   - `_final_object.diff`: Shows expected brownfield improvements:
     - `externalRef` populated on status (`locations/global/workforcePools/iamworkforcepool-${uniqueId}`).
     - Legacy-specific annotations (`cnrm.cloud.google.com/state-into-spec: absent`) omitted in direct mode.
     - Direct controller maintains 0-write steady-state during re-reconciliation.
   - `_http.diff` & `_http_mock.diff`:
     - Show expected clean REST GAPIC requests with standard direct controller semantics.
