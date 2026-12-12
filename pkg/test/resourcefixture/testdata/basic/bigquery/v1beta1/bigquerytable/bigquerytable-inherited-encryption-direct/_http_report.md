# HTTP Lifecycle Report: `bigquerytable-inherited-encryption-direct`

- **Primary Resource:** `BigQueryTable` (`bigquery.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `bigquerytable-${uniqueId}`
- **Source Log:** `_http.log` (27 total HTTP entries, 21 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:37d5e31042cf6eaa`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.description` | **from:** `"A BigQuery Table that inherits its encryption key from its p...`<br>**to:** `"An UPDATED BigQuery Table that inherits its encryption key f...` | Yes (#17 `PUT`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `BigQueryDataset` | 5 | `CREATE`, `DELETE` |
| `KMSCryptoKey` | 11 | `CREATE`, `DELETE` |
| `KMSKeyRing` | 4 | `CREATE`, `DELETE` |
| `Service` | 1 | `CREATE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 14 | `CREATE` | `GET` `404` | `.../datasets/${datasetID}/tables/`<br>`bigquerytable-${uniqueId}` | Pre-create existence check |
| 15 | `CREATE` | `POST` `200` | `.../datasets/${datasetID}/tables` | Created resource |
| 16 | `UPDATE` | `GET` `200` | `.../datasets/${datasetID}/tables/`<br>`bigquerytable-${uniqueId}` | Pre-update read |
| 17 | `UPDATE` | `PUT` `200` | `.../datasets/${datasetID}/tables/`<br>`bigquerytable-${uniqueId}` | Updated resource (`PUT`) |
| 18 | `UPDATE` | `GET` `200` | `.../datasets/${datasetID}/tables/`<br>`bigquerytable-${uniqueId}` | Post-update read (matches `update.yaml`) |
| 19 | `DELETE` | `DELETE` `204` | `.../datasets/${datasetID}/tables/`<br>`bigquerytable-${uniqueId}` | Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 1/1 mutated fields from `update.yaml` sent in `UPDATE` phase (`PUT`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_bigquerytable-inherited-encryption-direct.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`204 No Content`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
