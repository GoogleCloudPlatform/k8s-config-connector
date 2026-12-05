# HTTP Lifecycle Report: `cloudspannerconnectionbasic`

- **Primary Resource:** `BigQueryConnectionConnection` (`bigqueryconnection.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `bigqueryconnectionconnection-${uniqueId}`
- **Source Log:** `_http.log` (19 total HTTP entries, 14 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:10f6e0cf55b07096`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.cloudSpanner.databaseRole` | **from:** `"admin"`<br>**to:** `"user"` | Yes (#13 `PATCH`) | Yes |
| `spec.cloudSpanner.maxParallelism` | **from:** `100`<br>**to:** `150` | Yes (#13 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `SpannerDatabase` | 8 | `CREATE`, `DELETE` |
| `SpannerInstance` | 6 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 11 | `CREATE` | `POST` `200` | `.../locations/us-central1/connections` | Created resource |
| 12 | `UPDATE` | `GET` `200` | `.../locations/us-central1/connections/`<br>`${connectionID}` | Pre-update read |
| 13 | `UPDATE` | `PATCH` `200` | `.../locations/us-central1/connections/`<br>`${connectionID}` | updateMask: cloudSpanner.databaseRole, cloudSpanner.maxParallelism |
| 14 | `DELETE` | `GET` `200` | `.../locations/us-central1/connections/`<br>`${connectionID}` | Pre-delete read |
| 15 | `DELETE` | `DELETE` `200` | `.../locations/us-central1/connections/`<br>`${connectionID}` | Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 2/2 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_cloudspannerconnectionbasic.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
