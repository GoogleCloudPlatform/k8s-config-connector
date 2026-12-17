# HTTP Lifecycle Report: `bigquerymodel-maximal`

- **Primary Resource:** `BigQueryModel` (`bigquery.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `bqmodelmax${uniqueId}`
- **Source Log:** `_http.log` (16 total HTTP entries, 10 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:66e00282a2391ff8`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.description` | **from:** `"Initial model description"`<br>**to:** `"Updated model description"` | Yes (#11 `PATCH`) | Yes |
| `spec.friendlyName` | **from:** `"Initial Friendly Name"`<br>**to:** `"Updated Friendly Name"` | Yes (#11 `PATCH`) | Yes |
| `spec.labels.env` | **from:** `"test"`<br>**to:** `"prod"` | Yes (#11 `PATCH`) | Yes |
| `spec.labels.phase` | **from:** `"initial"`<br>**to:** `"updated"` | Yes (#11 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `BigQueryDataset` | 5 | `CREATE`, `DELETE` |
| `BigQueryJob` | 5 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 8 | `CREATE` | `GET` `200` | `.../datasets/${datasetID}/models/`<br>`bqmodelmax${uniqueId}` | Pre-create read |
| 9 | `CREATE` | `PATCH` `200` | `.../datasets/${datasetID}/models/`<br>`bqmodelmax${uniqueId}` | Created resource |
| 10 | `UPDATE` | `GET` `200` | `.../datasets/${datasetID}/models/`<br>`bqmodelmax${uniqueId}` | Pre-update read |
| 11 | `UPDATE` | `PATCH` `200` | `.../datasets/${datasetID}/models/`<br>`bqmodelmax${uniqueId}` | Updated resource (`PATCH`) |
| 12 | `DELETE` | `GET` `200` | `.../datasets/${datasetID}/models/`<br>`bqmodelmax${uniqueId}` | Pre-delete read |
| 13 | `DELETE` | `DELETE` `204` | `.../datasets/${datasetID}/models/`<br>`bqmodelmax${uniqueId}` | Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 4/4 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_bigquerymodel-maximal.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`204 No Content`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
