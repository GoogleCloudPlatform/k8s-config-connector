# Migration Journal: FirestoreIndex

## Overview
Validated direct promotion readiness for `FirestoreIndex` (`firestore.cnrm.cloud.google.com/v1beta1`) using the test fixture in `pkg/test/resourcefixture/testdata/basic/firestore/v1beta1/firestoreindex`.

The fixture does not use the direct reconciler annotation in `create.yaml` and is fully eligible for migration testing from the legacy Terraform controller to the Direct controller.

## Real GCP Execution & Recording
- **Tool / Command**: `./hack/record-gcp TestMigrationToDirect/fixtures/firestoreindex$`
- **GCP Target**: Real GCP (`E2E_GCP_TARGET=real`)
- **GCP Project**: `cnrm-barni-4`
- **Principal**: `overseer-kcc-tester@cnrm-barni-4.iam.gserviceaccount.com`
- **Execution Window**: 2026-12-18T04:26:37Z - 2026-12-18T04:33:06Z

## 4-Phase Migration Results
1. **Phase 1 (Legacy Create)**:
   - Provisions the dependency `FirestoreDatabase` (`firestoredatabase-dep`) and the primary resource `FirestoreIndex` using the legacy Terraform controller.
   - Recorded API traffic to `_http_migration_phase1_legacy_create.log`.
2. **Phase 2 (Legacy Re-reconcile)**:
   - Applied no-op annotation (`re-reconcile-legacy-v1`) to trigger re-reconciliation while under legacy controller management.
   - Recorded 1 read-only `GET` request and 0 mutations in `_http_migration_phase2_legacy_re-reconciliation.log`.
3. **Phase 3 (Direct Takeover)**:
   - Applied `alpha.cnrm.cloud.google.com/reconciler: direct` annotation to transition management to the Direct controller.
   - The Direct controller resolved the existing resource identity from `status.name` and performed a clean **0-write no-op reconciliation** with a single read-only `GET` request.
   - Recorded API traffic to `_http_migration_phase3_direct_takeover.log`.
4. **Phase 4 (Direct Re-reconcile)**:
   - Applied no-op annotation (`re-reconcile-direct-v1`) to verify re-reconciliation behavior under the Direct controller.
   - The Direct controller performed a clean **0-write no-op reconciliation** with a single read-only `GET` request.
   - Recorded API traffic to `_http_migration_phase4_direct_re-reconciliation.log`.

## Takeover Diffs (`_migration_diffs.json`)
- Evaluated `_migration_diffs.json`: contains **zero** `"isNewObject": false` blocks across all phases.
- The only entries are `"isNewObject": true` for the initial creations of `FirestoreDatabase` and `FirestoreIndex`.
- Confirmed zero diffs between the legacy Terraform state and the Direct controller state.

## Cloud Audit Log Verification
Verified Cloud Audit Logs (`protoPayload.serviceName="firestore.googleapis.com"`) in project `cnrm-barni-4`:
- `google.firestore.admin.v1.FirestoreAdmin.CreateDatabase` (2026-12-18T04:26:38Z)
- `google.firestore.admin.v1.FirestoreAdmin.CreateIndex` (2026-12-18T04:26:55Z)
- **Zero** update or patch mutations during Phase 2, Phase 3, or Phase 4.
- `google.firestore.admin.v1.FirestoreAdmin.DeleteIndex` (2026-12-18T04:33:05Z)
- `google.firestore.admin.v1.FirestoreAdmin.DeleteDatabase` (2026-12-18T04:33:06Z)

## Mock Alignment & Verification
- Verified `TestMigrationToDirect/fixtures/firestoreindex$` passes cleanly against MockGCP (`E2E_GCP_TARGET=mock`).
- Verified `TestAllInSeries/fixtures/firestoreindex$` passes cleanly against MockGCP (`E2E_GCP_TARGET=mock`).
- Confirmed `FirestoreIndex` is not in the ratcheting exclusion list in `tests/e2e/ratcheting.go`.
- `DefaultController` in `pkg/controller/resourceconfig/static_config.go` remains `k8s.ReconcilerTypeTerraform` (promotion validation complete; ready for future default promotion).
