# HTTP Lifecycle Report: `securitycentermanagementsecuritycenterservice-maximal`

- **Primary Resource:** `SecurityCenterManagementSecurityCenterService` (`securitycentermanagement.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `event-threat-detection`
- **Source Log:** `_http.log` (5 total HTTP entries, 0 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:ea7899039ce6787e`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.intendedEnablementState` | **from:** `"ENABLED"`<br>**to:** `"INHERITED"` | Yes (#4 `PATCH`) | Yes |
| `spec.modules.`<br>`.CONFIGURABLE_CUSTOM_ROLE_WITH_PROHIBITED_PERMISSION.`<br>`.intendedEnablementState` | **from:** `"ENABLED"`<br>**to:** `"DISABLED"` | Yes (#4 `PATCH`) | Yes |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 1 | `CREATE` | `GET` `200` | `.../locations/global/securityCenterServices/`<br>`event-threat-detection` | Pre-create read |
| 2 | `CREATE` | `PATCH` `200` | `.../locations/global/securityCenterServices/`<br>`event-threat-detection` | Created resource |
| 3 | `UPDATE` | `GET` `200` | `.../locations/global/securityCenterServices/`<br>`event-threat-detection` | Pre-update read |
| 4 | `UPDATE` | `PATCH` `200` | `.../locations/global/securityCenterServices/`<br>`event-threat-detection` | updateMask: intendedEnablementState, modules |
| 5 | `DELETE` | `GET` `200` | `.../locations/global/securityCenterServices/`<br>`event-threat-detection` | Pre-delete read |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 2/2 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_securitycentermanagementsecuritycenterservice-maximal.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** No `DELETE` RPC required (resource is non-deletable or configured with abandon deletion policy).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
