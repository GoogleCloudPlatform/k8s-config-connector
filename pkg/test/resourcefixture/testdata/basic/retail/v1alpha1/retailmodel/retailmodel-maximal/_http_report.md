# HTTP Lifecycle Report: `retailmodel-maximal`

- **Primary Resource:** `RetailModel` (`retail.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `retailmodel-maximal-${uniqueId}`
- **Source Log:** `_http.log` (20 total HTTP entries, 8 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:e4a35a8d230464ed`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.filteringOption` | **from:** `"RECOMMENDATIONS_FILTERING_DISABLED"`<br>**to:** `"RECOMMENDATIONS_FILTERING_ENABLED"` | Yes (#17 `PATCH`) | Yes |
| `spec.periodicTuningState` | **from:** `"PERIODIC_TUNING_ENABLED"`<br>**to:** `"PERIODIC_TUNING_DISABLED"` | Yes (#17 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `RetailCatalog` | 8 | `CREATE`, `UPDATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 2 | `CREATE` | `GET` `404` | `.../locations/global/catalogs/default_catalog/models/`<br>`retailmodel-maximal-${uniqueId}` | Pre-create existence check |
| 3 | `CREATE` | `POST` `200` | `.../locations/global/catalogs/default_catalog/`<br>`models` | Created resource |
| 4 | `CREATE` | `GET` `200` | `.../locations/global/catalogs/default_catalog/models/`<br>`retailmodel-maximal-${uniqueId}` | Post-create read (matches `create.yaml`) |
| 6 | `CREATE` | `GET` `200` | `.../locations/global/catalogs/default_catalog/models/`<br>`retailmodel-maximal-${uniqueId}` | Post-create read (matches `create.yaml`) |
| 8 | `CREATE` | `GET` `200` | `.../locations/global/catalogs/default_catalog/models/`<br>`retailmodel-maximal-${uniqueId}` | Post-create read (matches `create.yaml`) |
| 10 | `CREATE` | `GET` `200` | `.../locations/global/catalogs/default_catalog/models/`<br>`retailmodel-maximal-${uniqueId}` | Post-create read (matches `create.yaml`) |
| 12 | `CREATE` | `GET` `200` | `.../locations/global/catalogs/default_catalog/models/`<br>`retailmodel-maximal-${uniqueId}` | Post-create read (matches `create.yaml`) |
| 14 | `UPDATE` | `GET` `200` | `.../locations/global/catalogs/default_catalog/models/`<br>`retailmodel-maximal-${uniqueId}` | Pre-update read |
| 16 | `UPDATE` | `GET` `200` | `.../locations/global/catalogs/default_catalog/models/`<br>`retailmodel-maximal-${uniqueId}` | Pre-update read |
| 17 | `UPDATE` | `PATCH` `200` | `.../locations/global/catalogs/default_catalog/models/`<br>`retailmodel-maximal-${uniqueId}` | updateMask: filteringOption, periodicTuningState |
| 18 | `UPDATE` | `GET` `200` | `.../locations/global/catalogs/default_catalog/models/`<br>`retailmodel-maximal-${uniqueId}` | Post-update read (matches `update.yaml`) |
| 19 | `DELETE` | `DELETE` `200` | `.../locations/global/catalogs/default_catalog/models/`<br>`retailmodel-maximal-${uniqueId}` | Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 2/2 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_retailmodel-maximal.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
