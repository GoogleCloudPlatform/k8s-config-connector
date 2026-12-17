# HTTP Lifecycle Report: `dataformconfig-maximal`

- **Primary Resource:** `DataformConfig` (`dataform.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `dataformconfig-maximal-${uniqueId}`
- **Source Log:** `_http.log` (33 total HTTP entries, 28 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:b45c8d42ce719e08`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.defaultKMSKeyNameRef` | **from:** `"df-key1-${uniqueId}"`<br>**to:** `"df-key2-${uniqueId}"` | Yes (#19 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `KMSCryptoKey` | 24 | `CREATE`, `DELETE` |
| `KMSKeyRing` | 4 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 16 | `CREATE` | `GET` `200` | `.../locations/us-east4/config` | Pre-create read |
| 17 | `CREATE` | `PATCH` `200` | `.../locations/us-east4/config` | Created resource |
| 18 | `UPDATE` | `GET` `200` | `.../locations/us-east4/config` | Pre-update read |
| 19 | `UPDATE` | `PATCH` `200` | `.../locations/us-east4/config` | updateMask: defaultKmsKeyName |
| 20 | `DELETE` | `GET` `200` | `.../locations/us-east4/config` | Pre-delete read |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 1/1 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_dataformconfig-maximal.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** No `DELETE` RPC required (resource is non-deletable or configured with abandon deletion policy).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
