# Migration Journal: VertexAIIndex

## Observations

### Test Fixture
- Fixture path: `pkg/test/resourcefixture/testdata/basic/vertexai/v1beta1/vertexaiindex`
- Resource: `VertexAIIndex` (`vertexai.cnrm.cloud.google.com/v1beta1`)
- Dependency resources: `ServiceIdentity`, `IAMPolicyMember`

### Real GCP Execution & Recording
- **GCP Project Used:** `cnrm-barni-4`
- **Execution Command:**
  ```bash
  KCC_VERTEX_AI_INDEX_TEST_BUCKET=cnrm-barni-4-vertexai-index-test-bucket KCC_VERTEX_AI_INDEX_TEST_DATA_URI=gs://cnrm-barni-4-vertexai-index-test-bucket/contents ./hack/record-gcp "TestMigrationToDirect/fixtures/vertexaiindex$"
  ```
- **Execution Result:**
  - The E2E test `TestMigrationToDirect/fixtures/vertexaiindex` ran against live GCP in project `cnrm-barni-4` and completed in ~56s with a PASS status.

### Takeover & Re-reconciliation Verification
- **Phase 1 (Legacy Create):** Successfully provisioned dependencies (`ServiceIdentity`, `IAMPolicyMember`) and the primary resource `VertexAIIndex` using the legacy Terraform controller (`_http_migration_phase1_legacy_create.log`).
- **Phase 2 (Legacy Re-reconcile):** Re-reconciled under the legacy controller with a no-op annotation; verified clean 0-write re-reconciliation with a single read-only GET request (`_http_migration_phase2_legacy_re-reconciliation.log`).
- **Phase 3 (Direct Takeover):** The Direct controller adopted the resource cleanly with a single read-only GET request and a **0-write no-op reconciliation** (`_http_migration_phase3_direct_takeover.log`). Zero diffs (`"isNewObject": false`) were detected.
- **Phase 4 (Direct Re-reconcile):** Re-reconciled with a no-op annotation under the Direct controller with a single read-only GET request and a **0-write no-op reconciliation** (`_http_migration_phase4_direct_re-reconciliation.log`). Zero diffs were detected.
- The recorded `_migration_diffs.json` contains only `"isNewObject": true` entries from the initial creation in Phase 1 and zero diffs during takeover (Phase 3) or direct re-reconciliation (Phase 4), confirming complete state compatibility between the legacy Terraform controller and the Direct controller.

### Ratcheting Exclusions
- Verified `VertexAIIndex` was removed from the ratcheting exclusions in `tests/e2e/ratcheting.go`.

### Hermetic MockGCP Execution
- Executed `TestMigrationToDirect` against MockGCP:
  - `RUN_E2E=1 E2E_GCP_TARGET=mock E2E_KUBE_TARGET=envtest go test -v ./tests/e2e -run "TestMigrationToDirect/fixtures/vertexaiindex$"`
  - Passed cleanly with 0 unexpected writes or diffs (~30s).
- Executed `TestAllInSeries` against MockGCP:
  - `./hack/compare-mock pkg/test/resourcefixture/testdata/basic/vertexai/v1beta1/vertexaiindex`
  - Passed cleanly with 0 unexpected writes or diffs (~51s).
