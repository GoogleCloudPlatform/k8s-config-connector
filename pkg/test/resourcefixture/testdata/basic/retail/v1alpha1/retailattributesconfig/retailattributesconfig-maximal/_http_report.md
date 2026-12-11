# HTTP Lifecycle Report: `retailattributesconfig-maximal`

- **Primary Resource:** `RetailAttributesConfig` (`retail.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `retailattributesconfig-maximal-${uniqueId}`
- **Source Log:** `_http.log` (7 total HTTP entries, 2 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:6360cb8182592e1e`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.catalogAttributes.brands.`<br>`.dynamicFacetableOption` | **from:** `"DYNAMIC_FACETABLE_ENABLED"`<br>**to:** `"DYNAMIC_FACETABLE_DISABLED"` | Yes (#5 `PATCH`) | Yes |
| `spec.catalogAttributes.brands.`<br>`.retrievableOption` | **from:** `"RETRIEVABLE_ENABLED"`<br>**to:** `"RETRIEVABLE_DISABLED"` | Yes (#5 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `RetailCatalog` | 2 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 2 | `CREATE` | `GET` `200` | `.../locations/global/catalogs/default_catalog/`<br>`attributesConfig` | Pre-create read |
| 3 | `CREATE` | `PATCH` `200` | `.../locations/global/catalogs/default_catalog/`<br>`attributesConfig` | Created resource |
| 4 | `UPDATE` | `GET` `200` | `.../locations/global/catalogs/default_catalog/`<br>`attributesConfig` | Pre-update read |
| 5 | `UPDATE` | `PATCH` `200` | `.../locations/global/catalogs/default_catalog/`<br>`attributesConfig` | updateMask: catalogAttributes |
| 6 | `DELETE` | `GET` `200` | `.../locations/global/catalogs/default_catalog/`<br>`attributesConfig` | Pre-delete read |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 2/2 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_retailattributesconfig-maximal.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** No `DELETE` RPC required (resource is non-deletable or configured with abandon deletion policy).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
