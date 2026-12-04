# HTTP Lifecycle Report: `retailcontrol-maximal`

- **Primary Resource:** `RetailControl` (`retail.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `retailcontrol-maximal-${uniqueId}`
- **Source Log:** `_http.log` (8 total HTTP entries, 2 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:b1c5a4343c41a330`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.displayName` | **from:** `"Maximal Control"`<br>**to:** `"Updated Maximal Control"` | Yes (#5 `PATCH`) | Yes |
| `spec.rule.boostAction.boost` | **from:** `0.5`<br>**to:** `0.8` | Yes (#5 `PATCH`) | Yes |
| `spec.rule.boostAction.`<br>`.productsFilter` | **from:** `"(id: ANY(\"product_1\", \"product_2\"))"`<br>**to:** `"(id: ANY(\"product_1\", \"product_3\"))"` | Yes (#5 `PATCH`) | Yes |
| `spec.rule.condition.`<br>`.activeTimeRange` | **from:** `[{"endTime": "2030-12-31T23:59:59Z", "startTime": "2027-01-01...`<br>**to:** `[{"endTime": "2030-12-31T23:59:59Z", "startTime": "2027-02-01...` | Yes (#5 `PATCH`) | Yes |
| `spec.rule.condition.queryTerms` | **from:** `[{"fullMatch": true, "value": "running shoes"}]`<br>**to:** `[{"fullMatch": true, "value": "athletic shoes"}]` | Yes (#5 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `RetailCatalog` | 2 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 2 | `CREATE` | `GET` `404` | `.../locations/global/catalogs/default_catalog/controls/`<br>`retailcontrol-maximal-${uniqueId}` | Pre-create existence check |
| 3 | `CREATE` | `POST` `200` | `.../locations/global/catalogs/default_catalog/`<br>`controls`<br>`?controlId=retailcontrol-maximal-${uniqueId}` | Created resource |
| 4 | `UPDATE` | `GET` `200` | `.../locations/global/catalogs/default_catalog/controls/`<br>`retailcontrol-maximal-${uniqueId}` | Pre-update read |
| 5 | `UPDATE` | `PATCH` `200` | `.../locations/global/catalogs/default_catalog/controls/`<br>`retailcontrol-maximal-${uniqueId}` | updateMask: displayName, rule |
| 6 | `DELETE` | `GET` `200` | `.../locations/global/catalogs/default_catalog/controls/`<br>`retailcontrol-maximal-${uniqueId}` | Pre-delete read |
| 7 | `DELETE` | `DELETE` `200` | `.../locations/global/catalogs/default_catalog/controls/`<br>`retailcontrol-maximal-${uniqueId}` | Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 5/5 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_retailcontrol-maximal.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
