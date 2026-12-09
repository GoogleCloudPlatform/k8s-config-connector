# HTTP Lifecycle Report: `exponentiallogmetric`

- **Primary Resource:** `LoggingLogMetric` (`logging.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `logginglogmetric-${uniqueId}`
- **Source Log:** `_http.log` (6 total HTTP entries, 0 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:d98e0a51955c4871`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.bucketOptions.`<br>`.exponentialBuckets.growthFactor` | **from:** `2.5`<br>**to:** `3.5` | Yes (#4 `PUT`) | Yes |
| `spec.bucketOptions.`<br>`.exponentialBuckets.`<br>`.numFiniteBuckets` | **from:** `4`<br>**to:** `5` | Yes (#4 `PUT`) | Yes |
| `spec.bucketOptions.`<br>`.exponentialBuckets.scale` | **from:** `0.5`<br>**to:** `0.7` | Yes (#4 `PUT`) | Yes |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 1 | `CREATE` | `GET` `404` | `.../metrics/`<br>`logginglogmetric-${uniqueId}` | Pre-create existence check |
| 2 | `CREATE` | `POST` `200` | `.../metrics` | Created resource |
| 3 | `UPDATE` | `GET` `200` | `.../metrics/`<br>`logginglogmetric-${uniqueId}` | Pre-update read |
| 4 | `UPDATE` | `PUT` `200` | `.../metrics/`<br>`logginglogmetric-${uniqueId}` | Updated resource (`PUT`) |
| 5 | `UPDATE` | `GET` `200` | `.../metrics/`<br>`logginglogmetric-${uniqueId}` | Post-update read (matches `update.yaml`) |
| 6 | `DELETE` | `DELETE` `200` | `.../metrics/`<br>`logginglogmetric-${uniqueId}` | Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 3/3 mutated fields from `update.yaml` sent in `UPDATE` phase (`PUT`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_exponentiallogmetric.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
