# HTTP Lifecycle Report: `aiplatformmodeldeploymentmonitoringjob-minimal`

- **Primary Resource:** `AIPlatformModelDeploymentMonitoringJob` (`aiplatform.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `aiplatformmodeldeploymentmonitoringjob-minimal-${uniqueId}`
- **Source Log:** `_http.log` (4 total HTTP entries, 0 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:2b05e38cc50203d2`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

_No `.spec` or `.metadata.labels` differences between `create.yaml` and `update.yaml`._

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 1 | `CREATE` | `GRPC` `200` | `/google.cloud.aiplatform.v1.JobService/`<br>`CreateModelDeploymentMonitoringJob` | Created resource |
| 2 | `DELETE` | `GRPC` `200` | `/google.cloud.aiplatform.v1.JobService/`<br>`GetModelDeploymentMonitoringJob` | Pre-delete read |
| 3 | `DELETE` | `GRPC` `200` | `/google.cloud.aiplatform.v1.JobService/`<br>`PauseModelDeploymentMonitoringJob` | Teardown (`GRPC`) |
| 4 | `DELETE` | `GRPC` `200` | `/google.cloud.aiplatform.v1.JobService/`<br>`DeleteModelDeploymentMonitoringJob` | LRO: delete -> done (sync)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** N/A (no `.spec` or `.metadata.labels` changes between `create.yaml` and `update.yaml`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_aiplatformmodeldeploymentmonitoringjob-minimal.golden.yaml` match `create.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
