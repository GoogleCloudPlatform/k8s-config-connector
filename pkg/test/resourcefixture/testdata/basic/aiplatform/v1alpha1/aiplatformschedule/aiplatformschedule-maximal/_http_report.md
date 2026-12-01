# HTTP Lifecycle Report: `aiplatformschedule-maximal`

- **Primary Resource:** `AIPlatformSchedule` (`aiplatform.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `aiplatformschedule-maximal-${uniqueId}`
- **Source Log:** `_http.log` (13 total HTTP entries, 6 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:b16610d9522a1c9b`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.allowQueueing` | **from:** `false`<br>**to:** `true` | Yes (#6 `GRPC`) | Yes |
| `spec.displayName` | **from:** `"Maximal Schedule"`<br>**to:** `"Maximal Schedule Updated"` | Yes (#6 `GRPC`) | Yes |
| `spec.maxConcurrentRunCount` | **from:** `1`<br>**to:** `2` | Yes (#6 `GRPC`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `StorageBucket` | 6 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 4 | `CREATE` | `GRPC` `200` | `/google.cloud.aiplatform.v1.ScheduleService/`<br>`CreateSchedule` | Created resource |
| 5 | `CREATE` | `GRPC` `200` | `/google.cloud.aiplatform.v1.ScheduleService/`<br>`GetSchedule` | Post-create read (matches `create.yaml`) |
| 6 | `UPDATE` | `GRPC` `200` | `/google.cloud.aiplatform.v1.ScheduleService/`<br>`UpdateSchedule` | updateMask: allowQueueing, displayName, maxConcurrentRunCount |
| 7 | `UPDATE` | `GRPC` `200` | `/google.cloud.aiplatform.v1.ScheduleService/`<br>`GetSchedule` | Post-update read (matches `update.yaml`) |
| 8 | `UPDATE` | `GRPC` `200` | `/google.cloud.aiplatform.v1.ScheduleService/`<br>`GetSchedule` | Post-update read (matches `update.yaml`) |
| 9 | `UPDATE` | `GRPC` `200` | `/google.cloud.aiplatform.v1.ScheduleService/`<br>`GetSchedule` | Post-update read (matches `update.yaml`) |
| 10 | `DELETE` | `GRPC` `200` | `/google.cloud.aiplatform.v1.ScheduleService/`<br>`DeleteSchedule` | LRO: delete -> done (sync)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 3/3 mutated fields from `update.yaml` sent in `UPDATE` phase (`GRPC` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_aiplatformschedule-maximal.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
