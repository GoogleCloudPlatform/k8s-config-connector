# HTTP Lifecycle Report: `securitycenterresourcevalueconfig-maximal`

- **Primary Resource:** `SecurityCenterResourceValueConfig` (`securitycenter.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `scresourcevalueconfig-max-${uniqueId}`
- **Source Log:** `_http.log` (24 total HTTP entries, 18 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:a9362f847e4e893c`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.description` | **from:** `"Maximal resource value config for securitycenter"`<br>**to:** `"Updated maximal resource value config for securitycenter"` | Yes (#13 `PATCH`) | Yes |
| `spec.resourceLabelsSelector.`<br>`.department` | **from:** `"security"`<br>**to:** `"compliance"` | Yes (#13 `PATCH`) | Yes |
| `spec.resourceLabelsSelector.env` | **from:** `"prod"`<br>**to:** `"staging"` | Yes (#13 `PATCH`) | Yes |
| `spec.resourceValue` | **from:** `"HIGH"`<br>**to:** `"LOW"` | Yes (#13 `PATCH`) | Yes |
| `spec.`<br>`.sensitiveDataProtectionMapping.`<br>`.highSensitivityMapping` | **from:** `"HIGH"`<br>**to:** `"LOW"` | Yes (#13 `PATCH`) | Yes |
| `spec.`<br>`.sensitiveDataProtectionMapping.`<br>`.mediumSensitivityMapping` | **from:** `"MEDIUM"`<br>**to:** `"LOW"` | Yes (#13 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `TagsTagKey` | 6 | `CREATE`, `DELETE` |
| `TagsTagValue` | 12 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 10 | `CREATE` | `GET` `404` | `/v1/organizations/${organizationID}/resourceValueConfigs/`<br>`scresourcevalueconfig-max-${uniqueId}` | Pre-create existence check |
| 11 | `CREATE` | `POST` `200` | `/v1/organizations/${organizationID}/`<br>`resourceValueConfigs:batchCreate` | Created resource |
| 12 | `UPDATE` | `GET` `200` | `/v1/organizations/${organizationID}/resourceValueConfigs/`<br>`scresourcevalueconfig-max-${uniqueId}` | Pre-update read |
| 13 | `UPDATE` | `PATCH` `200` | `/v1/organizations/${organizationID}/resourceValueConfigs/`<br>`scresourcevalueconfig-max-${uniqueId}` | updateMask: description, resourceLabelsSelector, resourceValue, sensitiveDataProtectionMapping |
| 14 | `DELETE` | `GET` `200` | `/v1/organizations/${organizationID}/resourceValueConfigs/`<br>`scresourcevalueconfig-max-${uniqueId}` | Pre-delete read |
| 15 | `DELETE` | `DELETE` `200` | `/v1/organizations/${organizationID}/resourceValueConfigs/`<br>`scresourcevalueconfig-max-${uniqueId}` | Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 6/6 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_securitycenterresourcevalueconfig-maximal.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
