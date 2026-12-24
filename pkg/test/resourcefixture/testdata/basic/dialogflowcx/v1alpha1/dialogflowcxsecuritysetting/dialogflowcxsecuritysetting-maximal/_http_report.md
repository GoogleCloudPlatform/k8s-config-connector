# HTTP Lifecycle Report: `dialogflowcxsecuritysetting-maximal`

- **Primary Resource:** `DialogflowCXSecuritySetting` (`dialogflowcx.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `dialogflowcxsecuritysetting-${uniqueId}`
- **Source Log:** `_http.log` (5 total HTTP entries, 0 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:e5fbb27b597c055f`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.displayName` | **from:** `"securitysetting-max-${uniqueId}"`<br>**to:** `"updated-securitysetting-max-${uniqueId}"` | Yes (#3 `PATCH`) | Yes |
| `spec.retentionWindowDays` | **from:** `7`<br>**to:** `14` | Yes (#3 `PATCH`) | Yes |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 1 | `CREATE` | `POST` `200` | `.../locations/us-central1/`<br>`securitySettings` | Created resource |
| 2 | `UPDATE` | `GET` `200` | `.../locations/us-central1/securitySettings/`<br>`59babd0fc3d164b2` | Pre-update read |
| 3 | `UPDATE` | `PATCH` `200` | `.../locations/us-central1/securitySettings/`<br>`59babd0fc3d164b2` | updateMask: displayName, retentionWindowDays |
| 4 | `DELETE` | `GET` `200` | `.../locations/us-central1/securitySettings/`<br>`59babd0fc3d164b2` | Pre-delete read |
| 5 | `DELETE` | `DELETE` `200` | `.../locations/us-central1/securitySettings/`<br>`59babd0fc3d164b2` | Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 2/2 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_dialogflowcxsecuritysetting-maximal.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
