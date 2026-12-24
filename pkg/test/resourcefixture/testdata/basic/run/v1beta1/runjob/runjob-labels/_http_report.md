# HTTP Lifecycle Report: `runjob-labels`

- **Primary Resource:** `RunJob` (`run.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `runjob-labels`
- **Source Log:** `_http.log` (9 total HTTP entries, 0 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:9cb178ff655e388b`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.template.labels.`<br>`.template-label` | **from:** `"initial-val"`<br>**to:** `"updated-val"` | Yes (#5 `PATCH`) | Yes |
| `spec.template.template.`<br>`.containers` | **from:** `[{"image": "us-docker.pkg.dev/cloudrun/container/hello"}]`<br>**to:** `[{"image": "us-docker.pkg.dev/cloudrun/container/hello:latest"}]` | Yes (#5 `PATCH`) | Yes |
| `metadata.labels.custom-label` | **from:** `"foo"`<br>**to:** `"bar"` | Yes (#5 `PATCH`) | Yes |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 1 | `CREATE` | `GET` `404` | `.../locations/us-central1/jobs/`<br>`${jobID}` | Pre-create existence check |
| 2 | `CREATE` | `POST` `200` | `.../locations/us-central1/jobs`<br>`?jobId=${jobID}` | LRO: create -> done (#3)<br>Created resource |
| 4 | `UPDATE` | `GET` `200` | `.../locations/us-central1/jobs/`<br>`${jobID}` | Pre-update read |
| 5 | `UPDATE` | `PATCH` `200` | `.../locations/us-central1/jobs/`<br>`${jobID}` | LRO: update -> done (#6)<br>Updated resource (`PATCH`) |
| 7 | `UPDATE` | `GET` `200` | `.../locations/us-central1/jobs/`<br>`${jobID}` | Post-update read (matches `update.yaml`) |
| 8 | `DELETE` | `DELETE` `200` | `.../locations/us-central1/jobs/`<br>`${jobID}` | LRO: delete -> done (#9)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 3/3 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_runjob-labels.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
