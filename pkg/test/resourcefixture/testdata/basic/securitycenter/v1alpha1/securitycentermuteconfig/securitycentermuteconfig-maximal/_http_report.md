# HTTP Lifecycle Report: `securitycentermuteconfig-maximal`

- **Primary Resource:** `SecurityCenterMuteConfig` (`securitycenter.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `scmuteconfig-max-${uniqueId}`
- **Source Log:** `_http.log` (6 total HTTP entries, 0 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:0acc515721f67102`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.description` | **from:** `"Maximal SecurityCenterMuteConfig description"`<br>**to:** `"Updated Maximal SecurityCenterMuteConfig description"` | Yes (#4 `PATCH`) | Yes |
| `spec.filter` | **from:** `"category = \"VULNERABILITY\" AND severity = \"LOW\""`<br>**to:** `"category = \"VULNERABILITY\" AND severity = \"MEDIUM\""` | Yes (#4 `PATCH`) | Yes |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 1 | `CREATE` | `GET` `404` | `/v1/organizations/${organizationID}/muteConfigs/`<br>`scmuteconfig-max-${uniqueId}` | Pre-create existence check |
| 2 | `CREATE` | `POST` `200` | `/v1/organizations/${organizationID}/`<br>`muteConfigs`<br>`?muteConfigId=scmuteconfig-max-${uniqueId}` | Created resource |
| 3 | `UPDATE` | `GET` `200` | `/v1/organizations/${organizationID}/muteConfigs/`<br>`scmuteconfig-max-${uniqueId}` | Pre-update read |
| 4 | `UPDATE` | `PATCH` `200` | `/v1/organizations/${organizationID}/muteConfigs/`<br>`scmuteconfig-max-${uniqueId}` | updateMask: description, filter |
| 5 | `DELETE` | `GET` `200` | `/v1/organizations/${organizationID}/muteConfigs/`<br>`scmuteconfig-max-${uniqueId}` | Pre-delete read |
| 6 | `DELETE` | `DELETE` `200` | `/v1/organizations/${organizationID}/muteConfigs/`<br>`scmuteconfig-max-${uniqueId}` | Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 2/2 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_securitycentermuteconfig-maximal.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
