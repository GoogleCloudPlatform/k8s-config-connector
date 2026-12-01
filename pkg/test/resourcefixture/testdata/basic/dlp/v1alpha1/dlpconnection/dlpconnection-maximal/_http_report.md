# HTTP Lifecycle Report: `dlpconnection-maximal`

- **Primary Resource:** `DLPConnection` (`dlp.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `dlpconnection-maximal-${uniqueId}`
- **Source Log:** `_http.log` (12 total HTTP entries, 5 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:45cf0c084ab0555e`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.cloudSQL.maxConnections` | **from:** `5`<br>**to:** `10` | Yes (#6 `PATCH`) | Yes |
| `spec.cloudSQL.usernamePassword.`<br>`.username` | **from:** `"myuser"`<br>**to:** `"updateduser"` | Yes (#6 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `SecretManagerSecret` | 5 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 4 | `CREATE` | `POST` `200` | `.../locations/us-central1/connections` | Created resource |
| 5 | `UPDATE` | `GET` `200` | `.../locations/us-central1/connections/`<br>`csql-2207c2f91de5daaf` | Pre-update read |
| 6 | `UPDATE` | `PATCH` `200` | `.../locations/us-central1/connections/`<br>`csql-2207c2f91de5daaf` | updateMask: cloudSql |
| 7 | `DELETE` | `GET` `200` | `.../locations/us-central1/connections/`<br>`csql-2207c2f91de5daaf` | Pre-delete read |
| 8 | `DELETE` | `DELETE` `200` | `.../locations/us-central1/connections/`<br>`csql-2207c2f91de5daaf` | Deleted resource |
| 9 | `DELETE` | `GET` `200` | `.../secrets/smsecret-${uniqueId}/versions/`<br>`1` | Pre-delete read |
| 10 | `DELETE` | `POST` `200` | `.../secrets/smsecret-${uniqueId}/versions/`<br>`1:destroy` | Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 2/2 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_dlpconnection-maximal.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
