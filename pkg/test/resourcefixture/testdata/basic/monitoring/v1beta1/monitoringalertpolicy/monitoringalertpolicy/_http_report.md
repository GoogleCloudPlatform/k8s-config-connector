# HTTP Lifecycle Report: `monitoringalertpolicy`

- **Primary Resource:** `MonitoringAlertPolicy` (`monitoring.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `monitoringalertpolicy-${uniqueId}`
- **Source Log:** `_http.log` (17 total HTTP entries, 12 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:0e9faedf11b95b0a`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.alertStrategy.autoClose` | **from:** `"1800s"`<br>**to:** `"3600s"` | Yes (#9 `GRPC`) | Yes |
| `spec.alertStrategy.`<br>`.notificationPrompts` | **from:** `["OPENED"]`<br>**to:** `["OPENED", "CLOSED"]` | Yes (#9 `GRPC`) | Yes |
| `spec.combiner` | **from:** `"AND_WITH_MATCHING_RESOURCE"`<br>**to:** `"OR"` | Yes (#9 `GRPC`) | Yes |
| `spec.conditions` | **from:** `[{"conditionThreshold": {"aggregations": [{"alignmentPeriod":...`<br>**to:** `[{"conditionThreshold": {"aggregations": [{"alignmentPeriod":...` | Yes (#9 `GRPC`) | Yes |
| `spec.displayName` | **from:** `"Test Alert Policy"`<br>**to:** `"Updated Test Alert Policy"` | Yes (#9 `GRPC`) | Yes |
| `spec.documentation.content` | **from:** `"Introduction to alerting\nAlerting gives timely awareness to...`<br>**to:** `"“Just the place for a Snark!” the Bellman cried,\nAs he ...` | Yes (#9 `GRPC`) | Yes |
| `spec.enabled` | **from:** `true`<br>**to:** `false` | Yes (#9 `GRPC`) | Yes |
| `spec.notificationChannels` | **from:** `[{"name": "monitoringnotificationchannel1-${uniqueId}"}, {"na...`<br>**to:** `[{"name": "monitoringnotificationchannel3-${uniqueId}"}, {"na...` | Yes (#9 `GRPC`) | Yes |
| `spec.severity` | **from:** `"WARNING"`<br>**to:** `"ERROR"` | Yes (#9 `GRPC`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `MonitoringNotificationChannel` | 12 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 7 | `CREATE` | `GRPC` `200` | `/google.monitoring.v3.AlertPolicyService/`<br>`CreateAlertPolicy` | Created resource |
| 8 | `UPDATE` | `GRPC` `200` | `/google.monitoring.v3.AlertPolicyService/`<br>`GetAlertPolicy` | Pre-update read |
| 9 | `UPDATE` | `GRPC` `200` | `/google.monitoring.v3.AlertPolicyService/`<br>`UpdateAlertPolicy` | updateMask: alertStrategy, combiner, conditions, displayName, documentation, enabled, notificationChannels, severity |
| 10 | `UPDATE` | `GRPC` `200` | `/google.monitoring.v3.AlertPolicyService/`<br>`GetAlertPolicy` | Post-update read (matches `update.yaml`) |
| 11 | `DELETE` | `GRPC` `200` | `/google.monitoring.v3.AlertPolicyService/`<br>`DeleteAlertPolicy` | Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 9/9 mutated fields from `update.yaml` sent in `UPDATE` phase (`GRPC` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_monitoringalertpolicy.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`OK`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
