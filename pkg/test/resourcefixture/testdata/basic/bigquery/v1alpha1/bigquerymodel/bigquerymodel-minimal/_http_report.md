# HTTP Lifecycle Report: `bigquerymodel-minimal`

- **Primary Resource:** `BigQueryModel` (`bigquery.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `bqmodel${uniqueId}`
- **Source Log:** `_http.log` (14 total HTTP entries, 10 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:d7a690b0618251c6`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.description` | **from:** *(unset)*<br>**to:** `"Updated description for minimal model"` | Yes (#9 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `BigQueryDataset` | 5 | `CREATE`, `DELETE` |
| `BigQueryJob` | 5 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 8 | `CREATE` | `GET` `200` | `.../datasets/${datasetID}/models/`<br>`bqmodel${uniqueId}` | Pre-create read |
| 9 | `UPDATE` | `PATCH` `200` | `.../datasets/${datasetID}/models/`<br>`bqmodel${uniqueId}` | Updated resource (`PATCH`) |
| 10 | `DELETE` | `GET` `200` | `.../datasets/${datasetID}/models/`<br>`bqmodel${uniqueId}` | Pre-delete read |
| 11 | `DELETE` | `DELETE` `204` | `.../datasets/${datasetID}/models/`<br>`bqmodel${uniqueId}` | Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource acquired via existing state (`GET 200 OK` in `CREATE` phase).
- [x] **V2 (Update):** 1/1 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_bigquerymodel-minimal.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`204 No Content`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
