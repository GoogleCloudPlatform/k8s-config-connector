# HTTP Lifecycle Report: `monitoringnotificationchannel`

- **Primary Resource:** `MonitoringNotificationChannel` (`monitoring.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `monitoringnotificationchannel-${uniqueId}`
- **Source Log:** `_http.log` (5 total HTTP entries, 0 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:ed2494ed9f6cd299`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.description` | **from:** `"Sends notifications to indicated webhook URL using HTTP-stan...`<br>**to:** `"Sends notifications to newly indicated webhook URL using HTT...` | Yes (#3 `GRPC`) | Yes |
| `spec.labels.url` | **from:** `"http://hooks.example.com/notifications"`<br>**to:** `"http://hooks.example.com/notification"` | Yes (#3 `GRPC`) | Yes |
| `spec.labels.username` | **from:** `"admin"`<br>**to:** `"user"` | Yes (#3 `GRPC`) | Yes |
| `metadata.labels.key-one` | **from:** `"value-one"`<br>**to:** *(unset)* | Yes (#3 `GRPC`) | Yes |
| `metadata.labels.key-three` | **from:** *(unset)*<br>**to:** `"value-three"` | Yes (#3 `GRPC`) | Yes |
| `metadata.labels.key-two` | **from:** `"value-two"`<br>**to:** `"value-three"` | Yes (#3 `GRPC`) | Yes |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 1 | `CREATE` | `GRPC` `200` | `/google.monitoring.v3.NotificationChannelService/`<br>`CreateNotificationChannel` | Created resource |
| 2 | `CREATE` | `GRPC` `200` | `/google.monitoring.v3.NotificationChannelService/`<br>`GetNotificationChannel` | Post-create read (matches `create.yaml`) |
| 3 | `UPDATE` | `GRPC` `200` | `/google.monitoring.v3.NotificationChannelService/`<br>`UpdateNotificationChannel` | updateMask: description, labels, userLabels |
| 4 | `DELETE` | `GRPC` `200` | `/google.monitoring.v3.NotificationChannelService/`<br>`GetNotificationChannel` | Pre-delete read |
| 5 | `DELETE` | `GRPC` `200` | `/google.monitoring.v3.NotificationChannelService/`<br>`DeleteNotificationChannel` | Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 6/6 mutated fields from `update.yaml` sent in `UPDATE` phase (`GRPC` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_monitoringnotificationchannel.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`OK`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
