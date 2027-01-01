# FirestoreIndex MockGCP Alignment Journal

## Overview
This document records observations and learnings from verifying and matching MockGCP behavior with real GCP for `FirestoreIndex` (`firestore.cnrm.cloud.google.com/v1beta1`) as part of the brownfield migration workflow (Step 4: mockgcp).

## Mock Implementation
- **Service & Resource**: The mock implementation for Cloud Firestore indexes is located in `mockgcp/mockfirestore/composite.go`, implementing `CreateIndex`, `GetIndex`, `ListIndexes`, and `DeleteIndex` from `google.firestore.admin.v1.FirestoreAdmin`.
- **Field Defaulting**:
  - `density`: Defaults to `Index_SPARSE_ALL` when unspecified.
  - `__name__` field: GCP automatically appends the `__name__` field to composite indexes. For Datastore mode (`apiScope: DATASTORE_MODE_API`), `__name__` always defaults to `ASCENDING` order.
- **Normalization**:
  - `mockgcp/mockfirestore/normalize.go` normalizes the server-generated index identifier to `${indexID}` using `Previsit` scoped to `firestore.googleapis.com`.

## Real GCP Recording
- **Tool**: `hack/record-gcp "fixtures/^firestoreindex$"`
- **Target Project**: `cnrm-barni-4`
- **Timestamps**:
  - Start Time: `2026-12-17 16:01:33 PST` (`2026-12-18 00:01:33 UTC`)
  - End Time: `2026-12-17 16:27:50 PST` (`2026-12-18 00:27:50 UTC`)
- **Lifecycle & Duration**:
  - Creation of `FirestoreDatabase` dependency (`firestoredatabase-dep`) takes ~30 seconds.
  - Creation of `FirestoreIndex` composite index on real GCP takes ~5-6 minutes as GCP builds the composite index asynchronously.
  - Deletion of the database dependency initiates a long-running operation that takes ~4-5 minutes to finalize on real GCP.
  - `TestAllInSeries` runs both direct controller and fallback (Terraform controller) runs, taking ~24 minutes total.
- **Generated Artifacts**:
  - `_audit_probe.log` recorded and verified with `X-Audit-Probe: true` for both `FirestoreDatabase` and `FirestoreIndex`.
  - `_http_report.md` generated with validation status `PASS` (7/7 checks passed).
  - Recorded golden HTTP logs (`_http.log`) matched existing golden logs without discrepancies or leaks of volatile/sensitive data.

## Mock Alignment & Verification
- `hack/compare-mock "fixtures/^firestoreindex$"` executed and passed cleanly.
- `go test -v ./pkg/test/resourcefixture -run "TestGoldenLogAlignment/firestore/v1beta1/firestoreindex"` passed with 0 errors.
- `./dev/ci/presubmits/tests-e2e-fixtures-suite firestore` ran across all 10 Firestore test fixtures and passed in 1m7s.
