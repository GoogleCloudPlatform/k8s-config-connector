# HTTP Lifecycle Report: `runjob-gcsvolume`

- **Primary Resource:** `RunJob` (`run.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `runjob-${uniqueId}`
- **Source Log:** `_http.log` (21 total HTTP entries, 12 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:08288886ee9d1938`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.template.template.volumes` | **from:** `[{"gcs": {"bucketRef": {"name": "storagebucket-1-${uniqueId}"...`<br>**to:** `[{"gcs": {"bucketRef": {"name": "storagebucket-2-${uniqueId}"...` | Yes (#11 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `StorageBucket` | 12 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 7 | `CREATE` | `GET` `404` | `.../locations/us-central1/jobs/`<br>`${jobID}` | Pre-create existence check |
| 8 | `CREATE` | `POST` `200` | `.../locations/us-central1/jobs`<br>`?jobId=${jobID}` | LRO: create -> done (#9)<br>Created resource |
| 10 | `UPDATE` | `GET` `200` | `.../locations/us-central1/jobs/`<br>`${jobID}` | Pre-update read |
| 11 | `UPDATE` | `PATCH` `200` | `.../locations/us-central1/jobs/`<br>`${jobID}` | LRO: update -> done (#12)<br>Updated resource (`PATCH`) |
| 13 | `UPDATE` | `GET` `200` | `.../locations/us-central1/jobs/`<br>`${jobID}` | Post-update read (matches `update.yaml`) |
| 14 | `DELETE` | `DELETE` `200` | `.../locations/us-central1/jobs/`<br>`${jobID}` | LRO: delete -> done (#15)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 1/1 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_runjob-gcsvolume.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
