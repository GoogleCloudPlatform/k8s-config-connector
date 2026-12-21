# HTTP Lifecycle Report: `bigquerymigrationmigrationworkflow-maximal`

- **Primary Resource:** `BigQueryMigrationMigrationWorkflow` (`bigquerymigration.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `bigquerymigrationworkflow-${uniqueId}`
- **Source Log:** `_http.log` (4 total HTTP entries, 0 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:8adf6b7a9d62d03f`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

_No `.spec` or `.metadata.labels` differences between `create.yaml` and `update.yaml`._

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 1 | `CREATE` | `GRPC` `200` | `/google.cloud.bigquery.migration.v2.MigrationService/`<br>`CreateMigrationWorkflow` | Created resource |
| 2 | `CREATE` | `GRPC` `200` | `/google.cloud.bigquery.migration.v2.MigrationService/`<br>`GetMigrationWorkflow` | Post-create read (matches `create.yaml`) |
| 3 | `DELETE` | `GRPC` `200` | `/google.cloud.bigquery.migration.v2.MigrationService/`<br>`GetMigrationWorkflow` | Pre-delete read |
| 4 | `DELETE` | `GRPC` `200` | `/google.cloud.bigquery.migration.v2.MigrationService/`<br>`DeleteMigrationWorkflow` | Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** N/A (no `.spec` or `.metadata.labels` changes between `create.yaml` and `update.yaml`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_bigquerymigrationmigrationworkflow-maximal.golden.yaml` match `create.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`OK`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
