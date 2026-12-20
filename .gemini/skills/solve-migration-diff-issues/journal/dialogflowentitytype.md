# Migration Journal: DialogflowEntityType

## Observations

### Test Fixtures
- Resource: `DialogflowEntityType` (`dialogflow.cnrm.cloud.google.com/v1alpha1`)
- Tested Fixtures:
  - `pkg/test/resourcefixture/testdata/basic/dialogflow/v1alpha1/dialogflowentitytype/dialogflowentitytypeautogen`

### Real GCP Execution & Recording
- **GCP Project Used:** `cnrm-barni-4`
- **Execution Command:**
  ```bash
  ./hack/record-gcp TestMigrationToDirect/fixtures/dialogflowentitytypeautogen$
  ```
- **Execution Result:**
  - E2E migration test ran against live GCP and passed cleanly.

### Takeover & Re-reconciliation Verification
- **Phase 1 (Legacy Create):** Successfully provisioned `DialogflowAgent` and `DialogflowEntityType` using the legacy Terraform controller (`_http_migration_phase1_legacy_create.log`).
- **Phase 2 (Legacy Re-reconcile):** Re-reconciled under the legacy controller with a no-op annotation; only read requests (`GET https://dialogflow.googleapis.com/v2/projects/${projectId}/agent/entityTypes/${entityTypeID}?alt=json`) were made (`_http_migration_phase2_legacy_re-reconciliation.log`).
- **Phase 3 (Direct Takeover):** The Direct controller adopted the resource cleanly with a single read-only `GET` request (`GET https://dialogflow.googleapis.com/v2/projects/${projectId}/agent/entityTypes/${entityTypeID}?%24alt=json%3Benum-encoding%3Dint`) and a **0-write no-op reconciliation** (`_http_migration_phase3_direct_takeover.log`). Zero takeover diffs (`"isNewObject": false`) were detected.
- **Phase 4 (Direct Re-reconcile):** Re-reconciled with a no-op annotation under the Direct controller with a single read-only `GET` request and a **0-write no-op reconciliation** (`_http_migration_phase4_direct_re-reconciliation.log`). Zero diffs were detected.
- The recorded `_migration_diffs.json` file confirms that there are zero `"isNewObject": false` diff blocks for `DialogflowEntityType`. Full state compatibility is maintained between the legacy Terraform controller and the direct controller without any need for comparison adjustments or diff suppressions.

### Ratcheting Exclusions & Mock Verification
- `DialogflowEntityType` was verified to not be present in the ratcheting exclusions list in `tests/e2e/ratcheting.go`.
- Hermetic MockGCP migration validation was also verified (`RUN_E2E=1 E2E_GCP_TARGET=mock E2E_KUBE_TARGET=envtest go test -v ./tests/e2e -run TestMigrationToDirect/fixtures/dialogflowentitytypeautogen$`) and passed cleanly.
- `TestAllInSeries` fixtures were also verified against MockGCP via `./hack/compare-mock` and passed cleanly.
