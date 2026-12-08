# HTTP Lifecycle Report: `securitycentermanagementsecurityhealthanalyticscustommodule-minimal`

- **Primary Resource:** `SecurityCenterManagementSecurityHealthAnalyticsCustomModule` (`securitycentermanagement.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `sccshacm-min-${uniqueId}`
- **Source Log:** `_http.log` (5 total HTTP entries, 0 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:573447a91c710dd4`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.enablementState` | **from:** `"ENABLED"`<br>**to:** `"DISABLED"` | Yes (#3 `PATCH`) | Yes |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 1 | `CREATE` | `POST` `200` | `.../locations/global/`<br>`securityHealthAnalyticsCustomModules` | Created resource |
| 2 | `UPDATE` | `GET` `200` | `.../locations/global/securityHealthAnalyticsCustomModules/`<br>`15655593957689149865` | Pre-update read |
| 3 | `UPDATE` | `PATCH` `200` | `.../locations/global/securityHealthAnalyticsCustomModules/`<br>`15655593957689149865` | updateMask: enablementState |
| 4 | `UPDATE` | `GET` `200` | `.../locations/global/securityHealthAnalyticsCustomModules/`<br>`15655593957689149865` | Post-update read (matches `update.yaml`) |
| 5 | `DELETE` | `DELETE` `200` | `.../locations/global/securityHealthAnalyticsCustomModules/`<br>`15655593957689149865` | Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 1/1 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_securitycentermanagementsecurityhealthanalyticscustommodule-minimal.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
