# HTTP Lifecycle Report: `monitoringalertpolicysqlrowcount`

- **Primary Resource:** `MonitoringAlertPolicy` (`monitoring.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `monitoringalertpolicy-${uniqueId}`
- **Source Log:** `_http.log` (16 total HTTP entries, 11 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:c42dd5f948620fab`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.conditions` | **from:** `[{"conditionSql": {"minutes": {"periodicity": 5}, "query": "S...`<br>**to:** `[{"conditionSql": {"minutes": {"periodicity": 10}, "query": "...` | Yes (#9 `GRPC`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `LoggingLink` | 6 | `CREATE`, `DELETE` |
| `LoggingLogBucket` | 5 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 7 | `CREATE` | `GRPC` `200` | `/google.monitoring.v3.AlertPolicyService/`<br>`CreateAlertPolicy` | Created resource |
| 8 | `UPDATE` | `GRPC` `200` | `/google.monitoring.v3.AlertPolicyService/`<br>`GetAlertPolicy` | Pre-update read |
| 9 | `UPDATE` | `GRPC` `200` | `/google.monitoring.v3.AlertPolicyService/`<br>`UpdateAlertPolicy` | updateMask: conditions |
| 10 | `UPDATE` | `GRPC` `200` | `/google.monitoring.v3.AlertPolicyService/`<br>`GetAlertPolicy` | Post-update read (matches `update.yaml`) |
| 11 | `DELETE` | `GRPC` `200` | `/google.monitoring.v3.AlertPolicyService/`<br>`DeleteAlertPolicy` | Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 1/1 mutated fields from `update.yaml` sent in `UPDATE` phase (`GRPC` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_monitoringalertpolicysqlrowcount.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`OK`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
