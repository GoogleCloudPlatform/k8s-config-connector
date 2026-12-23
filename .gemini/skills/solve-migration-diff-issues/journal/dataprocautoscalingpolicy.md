# Migration Journal: DataprocAutoscalingPolicy

## Observations

### Test Fixtures
- Resource: `DataprocAutoscalingPolicy` (`dataproc.cnrm.cloud.google.com/v1beta1`)
- Tested Fixture:
  - `pkg/test/resourcefixture/testdata/basic/dataproc/v1beta1/dataprocautoscalingpolicy`

### Real GCP Execution & Recording
- **GCP Project Used:** `cnrm-barni-4`
- **Execution Command:**
  ```bash
  ./hack/record-gcp TestMigrationToDirect/fixtures/dataprocautoscalingpolicy$
  ```
- **Execution Result:**
  - Initial baseline run against live GCP failed in Phase 3 (Direct takeover) and Phase 4 (Direct re-reconciliation) with unexpected `PUT` write requests due to server-defaulted fields:
    - `basic_algorithm.cooldown_period` (`120s` vs unset)
    - `worker_config.min_instances` (`2` vs unset)
    - `worker_config.weight` (`1` vs unset)
    - `secondary_worker_config.weight` (`1` vs unset)
  - `Update()` in `pkg/controller/direct/dataproc/dataprocautoscalingpolicy_controller.go` previously used `mappers.OnlySpecFields` + `common.DiffForTopLevelFields`, which stripped non-spec fields but did not merge server-defaulted unset fields.
  - Refactored `Update()` to use `common.CompareBrownfieldSpec` to properly merge unset spec fields from actual state.
  - Re-recording against live GCP succeeded with clean 0-write takeover in Phase 3 and clean 0-write re-reconciliation in Phase 4.

### Takeover & Re-reconciliation Verification
- **Phase 1 (Legacy Create):** Successfully provisioned `DataprocAutoscalingPolicy` using the legacy DCL controller (`_http_migration_phase1_legacy_create.log`).
- **Phase 2 (Legacy Re-reconcile):** Re-reconciled under the legacy controller with a no-op annotation; only read requests (`GET https://dataproc.googleapis.com/v1/projects/${projectId}/locations/us-central1/autoscalingPolicies/...`) were made (`_http_migration_phase2_legacy_re-reconciliation.log`).
- **Phase 3 (Direct Takeover):** The Direct controller adopted the resource cleanly with a single read-only `GET` request and a **0-write no-op reconciliation** (`_http_migration_phase3_direct_takeover.log`). Zero takeover diffs (`"isNewObject": false`) were detected.
- **Phase 4 (Direct Re-reconcile):** Re-reconciled with a no-op annotation under the Direct controller with a single read-only `GET` request and a **0-write no-op reconciliation** (`_http_migration_phase4_direct_re-reconciliation.log`). Zero diffs were detected.
- The recorded `_migration_diffs.json` file confirms that there are zero `"isNewObject": false` diff blocks for `DataprocAutoscalingPolicy`. Full state compatibility is maintained between the legacy DCL controller and the direct controller.

### Ratcheting Exclusions
- `DataprocAutoscalingPolicy` was removed from the ratcheting exclusions list in `tests/e2e/ratcheting.go`.
- `TestAllInSeries` was validated and recorded against live GCP:
  - `fixtures/dataprocautoscalingpolicy$` (DCL default controller with re-reconciliation verified: 0-write re-reconciliation passed).
  - `fixtures/dataprocautoscalingpolicy-direct$` (Direct controller with re-reconciliation verified: 0-write re-reconciliation passed).
- MockGCP was updated to support cross-location lookup between `/locations/` and `/regions/` without breaking existing mock logs that expect `/locations/` URIs.
- `DataprocAutoscalingPolicyIdentity.FromExternal` was updated to support external references using the legacy `/locations/` format as well as canonical `/regions/`, ensuring `TestMigrationToDirect` passes hermetically against MockGCP.
