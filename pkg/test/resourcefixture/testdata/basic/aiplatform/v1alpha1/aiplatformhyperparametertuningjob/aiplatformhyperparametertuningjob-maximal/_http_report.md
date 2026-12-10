# HTTP Lifecycle Report: `aiplatformhyperparametertuningjob-maximal`

- **Primary Resource:** `AIPlatformHyperparameterTuningJob` (`aiplatform.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `hptjob-maximal-${uniqueId}`
- **Source Log:** `_http.log` (22 total HTTP entries, 5 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:9a925e76faa7a3b9`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

_No `update.yaml` in this fixture._

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `IAMServiceAccount` | 5 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 4 | `CREATE` | `GRPC` `200` | `/google.cloud.aiplatform.v1.JobService/`<br>`CreateHyperparameterTuningJob` | Created resource |
| 5 | `DELETE` | `GRPC` `200` | `/google.cloud.aiplatform.v1.JobService/`<br>`GetHyperparameterTuningJob` | Pre-delete read |
| 6 | `DELETE` | `GRPC` `200` | `/google.cloud.aiplatform.v1.JobService/`<br>`GetHyperparameterTuningJob` | Pre-delete read |
| 7 | `DELETE` | `GRPC` `200` | `/google.cloud.aiplatform.v1.JobService/`<br>`GetHyperparameterTuningJob` | Pre-delete read |
| 8 | `DELETE` | `GRPC` `200` | `/google.cloud.aiplatform.v1.JobService/`<br>`CancelHyperparameterTuningJob` | Deleted resource |
| 9 | `DELETE` | `GRPC` `200` | `/google.cloud.aiplatform.v1.JobService/`<br>`GetHyperparameterTuningJob` | Pre-delete read |
| 10 | `DELETE` | `GRPC` `200` | `/google.cloud.aiplatform.v1.JobService/`<br>`GetHyperparameterTuningJob` | Pre-delete read |
| 11 | `DELETE` | `GRPC` `200` | `/google.cloud.aiplatform.v1.JobService/`<br>`CancelHyperparameterTuningJob` | Deleted resource |
| 12 | `DELETE` | `GRPC` `200` | `/google.cloud.aiplatform.v1.JobService/`<br>`GetHyperparameterTuningJob` | Pre-delete read |
| 13 | `DELETE` | `GRPC` `200` | `/google.cloud.aiplatform.v1.JobService/`<br>`GetHyperparameterTuningJob` | Pre-delete read |
| 14 | `DELETE` | `GRPC` `200` | `/google.cloud.aiplatform.v1.JobService/`<br>`CancelHyperparameterTuningJob` | Deleted resource |
| 15 | `DELETE` | `GRPC` `200` | `/google.cloud.aiplatform.v1.JobService/`<br>`GetHyperparameterTuningJob` | Pre-delete read |
| 16 | `DELETE` | `GRPC` `200` | `/google.cloud.aiplatform.v1.JobService/`<br>`GetHyperparameterTuningJob` | Pre-delete read |
| 17 | `DELETE` | `GRPC` `200` | `/google.cloud.aiplatform.v1.JobService/`<br>`CancelHyperparameterTuningJob` | Deleted resource |
| 18 | `DELETE` | `GRPC` `200` | `/google.cloud.aiplatform.v1.JobService/`<br>`GetHyperparameterTuningJob` | Pre-delete read |
| 19 | `DELETE` | `GRPC` `200` | `/google.cloud.aiplatform.v1.JobService/`<br>`GetHyperparameterTuningJob` | Pre-delete read |
| 20 | `DELETE` | `GRPC` `200` | `/google.cloud.aiplatform.v1.JobService/`<br>`DeleteHyperparameterTuningJob` | LRO: delete -> done (sync)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** N/A (no `update.yaml` in fixture).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_aiplatformhyperparametertuningjob-maximal.golden.yaml` match `create.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`OK`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
