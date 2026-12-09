# HTTP Lifecycle Report: `batchjob-minimal`

- **Primary Resource:** `BatchJob` (`batch.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `batchjob-${uniqueId}`
- **Source Log:** `_http.log` (5 total HTTP entries, 0 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:f56c98600b1b52ba`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

_No `update.yaml` in this fixture._

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 1 | `CREATE` | `GET` `404` | `.../locations/us-west2/jobs/${jobID}` | Pre-create existence check |
| 2 | `CREATE` | `POST` `200` | `.../locations/us-west2/jobs`<br>`?jobId=${jobID}` | Created resource |
| 3 | `DELETE` | `GET` `200` | `.../locations/us-west2/jobs/${jobID}` | Pre-delete read |
| 4 | `DELETE` | `DELETE` `200` | `.../locations/us-west2/jobs/${jobID}` | LRO: delete -> done (#5)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** N/A (no `update.yaml` in fixture).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_batchjob-minimal.golden.yaml` match `create.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
