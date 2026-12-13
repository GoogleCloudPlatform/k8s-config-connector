# HTTP Lifecycle Report: `securitycenterresourcevalueconfig-minimal`

- **Primary Resource:** `SecurityCenterResourceValueConfig` (`securitycenter.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `scresourcevalueconfig-min-${uniqueId}`
- **Source Log:** `_http.log` (18 total HTTP entries, 12 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:3eb105826df15de8`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.resourceValue` | **from:** `"HIGH"`<br>**to:** `"MEDIUM"` | Yes (#10 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `TagsTagKey` | 6 | `CREATE`, `DELETE` |
| `TagsTagValue` | 6 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 7 | `CREATE` | `GET` `404` | `/v1/organizations/${organizationID}/resourceValueConfigs/`<br>`scresourcevalueconfig-min-${uniqueId}` | Pre-create existence check |
| 8 | `CREATE` | `POST` `200` | `/v1/organizations/${organizationID}/`<br>`resourceValueConfigs:batchCreate` | Created resource |
| 9 | `UPDATE` | `GET` `200` | `/v1/organizations/${organizationID}/resourceValueConfigs/`<br>`scresourcevalueconfig-min-${uniqueId}` | Pre-update read |
| 10 | `UPDATE` | `PATCH` `200` | `/v1/organizations/${organizationID}/resourceValueConfigs/`<br>`scresourcevalueconfig-min-${uniqueId}` | updateMask: resourceValue |
| 11 | `DELETE` | `GET` `200` | `/v1/organizations/${organizationID}/resourceValueConfigs/`<br>`scresourcevalueconfig-min-${uniqueId}` | Pre-delete read |
| 12 | `DELETE` | `DELETE` `200` | `/v1/organizations/${organizationID}/resourceValueConfigs/`<br>`scresourcevalueconfig-min-${uniqueId}` | Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 1/1 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_securitycenterresourcevalueconfig-minimal.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
