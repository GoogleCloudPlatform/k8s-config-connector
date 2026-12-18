# HTTP Lifecycle Report: `monitoringnotificationchannel`

- **Primary Resource:** `MonitoringNotificationChannel` (`monitoring.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `monitoringnotificationchannel-${uniqueId}`
- **Source Log:** `_http.log` (5 total HTTP entries, 0 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:65cb4900514f04c1`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.description` | **from:** `"Sends notifications to indicated webhook URL using HTTP-stan...`<br>**to:** `"Sends notifications to newly indicated webhook URL using HTT...` | Yes (#3 `PATCH`) | Yes |
| `spec.labels.url` | **from:** `"http://hooks.example.com/notifications"`<br>**to:** `"http://hooks.example.com/notification"` | Yes (#3 `PATCH`) | Yes |
| `spec.labels.username` | **from:** `"admin"`<br>**to:** `"user"` | Yes (#3 `PATCH`) | Yes |
| `metadata.labels.key-one` | **from:** `"value-one"`<br>**to:** *(unset)* | Yes (#3 `PATCH`) | Yes |
| `metadata.labels.key-three` | **from:** *(unset)*<br>**to:** `"value-three"` | Yes (#3 `PATCH`) | Yes |
| `metadata.labels.key-two` | **from:** `"value-two"`<br>**to:** `"value-three"` | Yes (#3 `PATCH`) | Yes |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 1 | `CREATE` | `POST` `200` | `.../notificationChannels` | Created resource |
| 2 | `CREATE` | `GET` `200` | `.../notificationChannels/`<br>`${notificationChannelID}` | Post-create read (matches `create.yaml`) |
| 3 | `UPDATE` | `PATCH` `200` | `.../notificationChannels/`<br>`${notificationChannelID}` | Updated resource (`PATCH`) |
| 4 | `UPDATE` | `GET` `200` | `.../notificationChannels/`<br>`${notificationChannelID}` | Post-update read (matches `update.yaml`) |
| 5 | `DELETE` | `DELETE` `200` | `.../notificationChannels/`<br>`${notificationChannelID}`<br>`?force=false` | Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 6/6 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_monitoringnotificationchannel.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
