# HTTP Lifecycle Report: `bigquerytable-externaldata-decimaltargettypes`

- **Primary Resource:** `BigQueryTable` (`bigquery.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `bigquerytable-${uniqueId}`
- **Source Log:** `_http.log` (11 total HTTP entries, 5 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:e0a598b8e0a5a468`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.description` | **from:** `"A BigQuery table with external data configuration and decima...`<br>**to:** `"An updated BigQuery table with modified decimalTargetTypes."` | Yes (#7 `PUT`) | Yes |
| `spec.externalDataConfiguration.`<br>`.decimalTargetTypes` | **from:** `["NUMERIC", "BIGNUMERIC"]`<br>**to:** `["NUMERIC", "BIGNUMERIC", "STRING"]` | Yes (#7 `PUT`) | Yes |
| `spec.friendlyName` | **from:** `"BigQuery Table"`<br>**to:** `"BigQuery Table Updated"` | Yes (#7 `PUT`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `BigQueryDataset` | 5 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 4 | `CREATE` | `GET` `404` | `.../datasets/${datasetID}/tables/`<br>`bigquerytable-${uniqueId}` | Pre-create existence check |
| 5 | `CREATE` | `POST` `200` | `.../datasets/${datasetID}/tables` | Created resource |
| 6 | `UPDATE` | `GET` `200` | `.../datasets/${datasetID}/tables/`<br>`bigquerytable-${uniqueId}` | Pre-update read |
| 7 | `UPDATE` | `PUT` `200` | `.../datasets/${datasetID}/tables/`<br>`bigquerytable-${uniqueId}` | Updated resource (`PUT`) |
| 8 | `UPDATE` | `GET` `200` | `.../datasets/${datasetID}/tables/`<br>`bigquerytable-${uniqueId}` | Post-update read (matches `update.yaml`) |
| 9 | `DELETE` | `DELETE` `204` | `.../datasets/${datasetID}/tables/`<br>`bigquerytable-${uniqueId}` | Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 3/3 mutated fields from `update.yaml` sent in `UPDATE` phase (`PUT`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_bigquerytable-externaldata-decimaltargettypes.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`204 No Content`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
