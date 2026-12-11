# HTTP Lifecycle Report: `advisorynotificationssetting-maximal`

- **Primary Resource:** `AdvisoryNotificationsSetting` (`advisorynotifications.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `advisorynotificationssetting-maximal-${uniqueId}`
- **Source Log:** `_http.log` (6 total HTTP entries, 1 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:a1bbb8b8717c993c`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.notificationSettings.`<br>`.NOTIFICATION_TYPE_SENSITIVE_ACTIONS.`<br>`.enabled` | **from:** `true`<br>**to:** `false` | Yes (#5 `PATCH`) | Yes |
| `spec.notificationSettings.`<br>`.NOTIFICATION_TYPE_THREAT_HORIZONS.`<br>`.enabled` | **from:** `true`<br>**to:** `false` | Yes (#5 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `Project` | 1 | `CREATE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 2 | `CREATE` | `GET` `200` | `.../locations/global/settings` | Pre-create read |
| 3 | `CREATE` | `PATCH` `200` | `.../locations/global/settings` | Created resource |
| 4 | `UPDATE` | `GET` `200` | `.../locations/global/settings` | Pre-update read |
| 5 | `UPDATE` | `PATCH` `200` | `.../locations/global/settings` | Updated resource (`PATCH`) |
| 6 | `DELETE` | `GET` `200` | `.../locations/global/settings` | Pre-delete read |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 2/2 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_advisorynotificationssetting-maximal.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** No `DELETE` RPC required (resource is non-deletable or configured with abandon deletion policy).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
