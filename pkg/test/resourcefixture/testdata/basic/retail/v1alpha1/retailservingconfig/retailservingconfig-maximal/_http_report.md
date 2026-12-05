# HTTP Lifecycle Report: `retailservingconfig-maximal`

- **Primary Resource:** `RetailServingConfig` (`retail.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `retailservingconfig-maximal-${uniqueId}`
- **Source Log:** `_http.log` (40 total HTTP entries, 34 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:df4e378c0cf867f0`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.displayName` | **from:** `"Maximal Serving Config"`<br>**to:** `"Updated Maximal Serving Config"` | Yes (#21 `PATCH`) | Yes |
| `spec.dynamicFacetSpec.mode` | **from:** `"ENABLED"`<br>**to:** `"DISABLED"` | Yes (#21 `PATCH`) | Yes |
| `spec.personalizationSpec.mode` | **from:** `"AUTO"`<br>**to:** `"DISABLED"` | Yes (#21 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `RetailCatalog` | 2 | `CREATE`, `DELETE` |
| `RetailControl` | 32 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 18 | `CREATE` | `GET` `404` | `.../locations/global/catalogs/default_catalog/servingConfigs/`<br>`retailservingconfig-maximal-${uniqueId}` | Pre-create existence check |
| 19 | `CREATE` | `POST` `200` | `.../locations/global/catalogs/default_catalog/`<br>`servingConfigs`<br>`?servingConfigId=retailservingconfig-maximal-${uniqueId}` | Created resource |
| 20 | `UPDATE` | `GET` `200` | `.../locations/global/catalogs/default_catalog/servingConfigs/`<br>`retailservingconfig-maximal-${uniqueId}` | Pre-update read |
| 21 | `UPDATE` | `PATCH` `200` | `.../locations/global/catalogs/default_catalog/servingConfigs/`<br>`retailservingconfig-maximal-${uniqueId}` | updateMask: displayName, dynamicFacetSpec, personalizationSpec |
| 22 | `DELETE` | `GET` `200` | `.../locations/global/catalogs/default_catalog/servingConfigs/`<br>`retailservingconfig-maximal-${uniqueId}` | Pre-delete read |
| 23 | `DELETE` | `DELETE` `200` | `.../locations/global/catalogs/default_catalog/servingConfigs/`<br>`retailservingconfig-maximal-${uniqueId}` | Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 3/3 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_retailservingconfig-maximal.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
