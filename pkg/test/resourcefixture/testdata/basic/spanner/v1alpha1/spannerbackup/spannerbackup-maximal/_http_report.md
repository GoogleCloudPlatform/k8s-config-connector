# HTTP Lifecycle Report: `spannerbackup-maximal`

- **Primary Resource:** `SpannerBackup` (`spanner.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `spannerbackup-maximal-${uniqueId}`
- **Source Log:** `_http.log` (20 total HTTP entries, 13 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:816216fb19b36162`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.expireTime` | **from:** `"2026-12-18T19:00:00Z"`<br>**to:** `"2026-12-25T19:00:00Z"` | Yes (#14 `GRPC`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `SpannerDatabase` | 8 | `CREATE`, `DELETE` |
| `SpannerInstance` | 5 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 10 | `CREATE` | `GRPC` `404` | `/google.spanner.admin.database.v1.DatabaseAdmin/`<br>`GetBackup` | Pre-create existence check |
| 11 | `CREATE` | `GRPC` `200` | `/google.spanner.admin.database.v1.DatabaseAdmin/`<br>`CreateBackup` | LRO: create -> done (#12)<br>Created resource |
| 13 | `UPDATE` | `GRPC` `200` | `/google.spanner.admin.database.v1.DatabaseAdmin/`<br>`GetBackup` | Pre-update read |
| 14 | `UPDATE` | `GRPC` `200` | `/google.spanner.admin.database.v1.DatabaseAdmin/`<br>`UpdateBackup` | updateMask: expireTime |
| 15 | `DELETE` | `GRPC` `200` | `/google.spanner.admin.database.v1.DatabaseAdmin/`<br>`GetBackup` | Pre-delete read |
| 16 | `DELETE` | `GRPC` `200` | `/google.spanner.admin.database.v1.DatabaseAdmin/`<br>`DeleteBackup` | Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 1/1 mutated fields from `update.yaml` sent in `UPDATE` phase (`GRPC` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_spannerbackup-maximal.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`OK`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
