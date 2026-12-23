# Migration Journal: DLPStoredInfoType

## Observations

### Test Fixtures
- Fixtures tested:
  - `pkg/test/resourcefixture/testdata/basic/dlp/v1beta1/dlpstoredinfotype/wordliststoredinfotype`
  - `pkg/test/resourcefixture/testdata/basic/dlp/v1beta1/dlpstoredinfotype/regexstoredinfotype`
  - `pkg/test/resourcefixture/testdata/basic/dlp/v1beta1/dlpstoredinfotype/cloudstoragepathstoredinfotype`
- Untestable fixtures against live GCP:
  - `cloudstoragefilesetstoredinfotype`: Requires access to pre-existing external bucket `aaa-dont-delete-kcc-dlp-testing` with `roles/storage.admin` granted via `IAMPolicyMember`. Fails on live GCP due to 403 Forbidden on `storage.buckets.getIamPolicy` on that external bucket (`Permission 'storage.buckets.getIamPolicy' denied on resource '//storage.googleapis.com/projects/_/buckets/aaa-dont-delete-kcc-dlp-testing'`).
  - `bigqueryfieldstoredinfotype`: Requires access to pre-existing external bucket `aaa-dont-delete-kcc-dlp-testing` for `outputPath`. Fails on live GCP because DLP service account cannot access the external bucket.

### Real GCP Execution & Recording
- **GCP Project Used:** `cnrm-barni-4`
- **Execution Commands:**
  ```bash
  ./hack/record-gcp TestMigrationToDirect/fixtures/wordliststoredinfotype$
  ./hack/record-gcp TestMigrationToDirect/fixtures/regexstoredinfotype$
  ./hack/record-gcp TestMigrationToDirect/fixtures/cloudstoragepathstoredinfotype$
  ```
- **Execution Results:**
  - `TestMigrationToDirect/fixtures/wordliststoredinfotype`: PASS (29.04s)
  - `TestMigrationToDirect/fixtures/regexstoredinfotype`: PASS (27.40s)
  - `TestMigrationToDirect/fixtures/cloudstoragepathstoredinfotype`: PASS (27.92s)

### Takeover & Re-reconciliation Verification
- **Phase 1 (Legacy Create):** Successfully provisioned `DLPStoredInfoType` resources using the DCL controller.
- **Phase 2 (Legacy Re-reconcile):** Re-reconciled under the DCL controller with a no-op annotation; no unexpected writes occurred.
- **Phase 3 (Direct Takeover):** The Direct controller adopted the resources cleanly with a single read-only GET request and a **0-write no-op reconciliation** (`_http_migration_phase3_direct_takeover.log`). Zero diffs (`"isNewObject": false`) were detected.
- **Phase 4 (Direct Re-reconcile):** Re-reconciled with a no-op annotation under the Direct controller with a single read-only GET request and a **0-write no-op reconciliation** (`_http_migration_phase4_direct_re-reconciliation.log`). Zero diffs were detected.
- The recorded `_migration_diffs.json` confirmed that there are zero `"isNewObject": false` diff blocks for `DLPStoredInfoType`. Full state compatibility is maintained between the legacy DCL controller and the direct controller.

### Hermetic MockGCP Verification
- Ran hermetic mock migration test on all recorded fixtures:
  ```bash
  E2E_GCP_TARGET=mock RUN_TESTS='TestMigrationToDirect/fixtures/(wordliststoredinfotype|regexstoredinfotype|cloudstoragepathstoredinfotype)$' ./dev/tasks/run-e2e
  ```
  All passed cleanly.

### Ratcheting Exclusions
- Verified `DLPStoredInfoType` is already absent from `tests/e2e/ratcheting.go`.
