# HTTP Lifecycle Report: `bigquerytable-view-direct`

- **Primary Resource:** `BigQueryTable` (`bigquery.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `bigquerytablesample${uniqueId}`
- **Source Log:** `_http.log` (16 total HTTP entries, 5 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:b536a27eae48dea0`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.friendlyName` | **from:** `"mv_test3"`<br>**to:** `"mv_test3_updated"` | Yes (#9 `PUT`) | Yes |
| `spec.labels.department_name` | **from:** `"marketing"`<br>**to:** `"hr"` | Yes (#9 `PUT`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `BigQueryDataset` | 5 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 4 | `CREATE` | `GET` `404` | `.../datasets/${datasetID}/tables/`<br>`bigquerytable-main-${uniqueId}` | Pre-create existence check |
| 5 | `CREATE` | `POST` `200` | `.../datasets/${datasetID}/tables` | Created resource |
| 6 | `CREATE` | `GET` `404` | `.../datasets/${datasetID}/tables/`<br>`bigquerytablesample${uniqueId}` | Post-create eventual-consistency poll |
| 7 | `CREATE` | `POST` `200` | `.../datasets/${datasetID}/tables` | Composite create follow-up (`POST`) |
| 8 | `UPDATE` | `GET` `200` | `.../datasets/${datasetID}/tables/`<br>`bigquerytablesample${uniqueId}` | Pre-update read |
| 9 | `UPDATE` | `PUT` `200` | `.../datasets/${datasetID}/tables/`<br>`bigquerytablesample${uniqueId}` | Updated resource (`PUT`) |
| 10 | `UPDATE` | `GET` `200` | `.../datasets/${datasetID}/tables/`<br>`bigquerytablesample${uniqueId}` | Post-update read (matches `update.yaml`) |
| 11 | `DELETE` | `GET` `200` | `.../datasets/${datasetID}/tables/`<br>`bigquerytablesample${uniqueId}` | Pre-delete read |
| 12 | `DELETE` | `DELETE` `204` | `.../datasets/${datasetID}/tables/`<br>`bigquerytablesample${uniqueId}` | Deleted resource |
| 13 | `DELETE` | `GET` `200` | `.../datasets/${datasetID}/tables/`<br>`bigquerytable-main-${uniqueId}` | Pre-delete read |
| 14 | `DELETE` | `DELETE` `204` | `.../datasets/${datasetID}/tables/`<br>`bigquerytable-main-${uniqueId}` | Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created via composite create (2 mutation RPCs) and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 2/2 mutated fields from `update.yaml` sent in `UPDATE` phase (`PUT`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_bigquerytable-view-direct.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`204 No Content`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
