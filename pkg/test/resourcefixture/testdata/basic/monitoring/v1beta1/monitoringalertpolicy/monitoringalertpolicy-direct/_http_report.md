# HTTP Lifecycle Report: `monitoringalertpolicy-direct`

- **Primary Resource:** `MonitoringAlertPolicy` (`monitoring.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `monitoringalertpolicy-${uniqueId}`
- **Source Log:** `_http.log` (9 total HTTP entries, 4 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:f2a575fa7e8f799a`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.displayName` | **from:** `"Test Direct Alert Policy"`<br>**to:** `"Updated Direct Alert Policy"` | Yes (#5 `GRPC`) | Yes |
| `spec.documentation.content` | **from:** `"Incident alert details"`<br>**to:** `"Updated incident alert details"` | Yes (#5 `GRPC`) | Yes |
| `spec.documentation.subject` | **from:** `"Alert: High CPU Usage Detected"`<br>**to:** `"Alert: CRITICAL High CPU Usage Detected"` | Yes (#5 `GRPC`) | Yes |
| `spec.severity` | **from:** `"WARNING"`<br>**to:** `"ERROR"` | Yes (#5 `GRPC`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `MonitoringNotificationChannel` | 4 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 3 | `CREATE` | `GRPC` `200` | `/google.monitoring.v3.AlertPolicyService/`<br>`CreateAlertPolicy` | Created resource |
| 4 | `UPDATE` | `GRPC` `200` | `/google.monitoring.v3.AlertPolicyService/`<br>`GetAlertPolicy` | Pre-update read |
| 5 | `UPDATE` | `GRPC` `200` | `/google.monitoring.v3.AlertPolicyService/`<br>`UpdateAlertPolicy` | updateMask: displayName, documentation, severity |
| 6 | `UPDATE` | `GRPC` `200` | `/google.monitoring.v3.AlertPolicyService/`<br>`GetAlertPolicy` | Post-update read (matches `update.yaml`) |
| 7 | `DELETE` | `GRPC` `200` | `/google.monitoring.v3.AlertPolicyService/`<br>`DeleteAlertPolicy` | Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 4/4 mutated fields from `update.yaml` sent in `UPDATE` phase (`GRPC` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_monitoringalertpolicy-direct.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`OK`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
