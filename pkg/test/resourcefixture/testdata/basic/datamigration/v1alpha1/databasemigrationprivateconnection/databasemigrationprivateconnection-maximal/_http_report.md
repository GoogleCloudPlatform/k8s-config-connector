# HTTP Lifecycle Report: `databasemigrationprivateconnection-maximal`

- **Primary Resource:** `DatabaseMigrationPrivateConnection` (`datamigration.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `db-pc-max-${uniqueId}`
- **Source Log:** `_http.log` (15 total HTTP entries, 8 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:790d19986373f146`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

_No `update.yaml` in this fixture._

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `ComputeNetwork` | 8 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 5 | `CREATE` | `GRPC` `404` | `/google.cloud.clouddms.v1.DataMigrationService/`<br>`GetPrivateConnection` | Pre-create existence check |
| 6 | `CREATE` | `GRPC` `200` | `/google.cloud.clouddms.v1.DataMigrationService/`<br>`CreatePrivateConnection` | LRO: create -> done (#8)<br>Created resource |
| 9 | `DELETE` | `GRPC` `200` | `/google.cloud.clouddms.v1.DataMigrationService/`<br>`GetPrivateConnection` | Pre-delete read |
| 10 | `DELETE` | `GRPC` `200` | `/google.cloud.clouddms.v1.DataMigrationService/`<br>`GetPrivateConnection` | Pre-delete read |
| 11 | `DELETE` | `GRPC` `200` | `/google.cloud.clouddms.v1.DataMigrationService/`<br>`DeletePrivateConnection` | LRO: delete -> done (#12)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** N/A (no `update.yaml` in fixture).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_databasemigrationprivateconnection-maximal.golden.yaml` match `create.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
