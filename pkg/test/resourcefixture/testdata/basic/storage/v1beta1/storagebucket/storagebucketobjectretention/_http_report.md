# HTTP Lifecycle Report: `storagebucketobjectretention`

- **Primary Resource:** `StorageBucket` (`storage.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `storagebucket-sample-${uniqueId}`
- **Source Log:** `_http.log` (7 total HTTP entries, 0 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:5bfebe3f8158a3ea`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `metadata.labels.newkey` | **from:** *(unset)*<br>**to:** `"newval"` | Yes (#4 `PATCH`) | Yes |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 1 | `CREATE` | `GET` `404` | `/storage/v1/b/`<br>`storagebucket-sample-${uniqueId}` | Pre-create existence check |
| 2 | `CREATE` | `POST` `200` | `/storage/v1/b`<br>`?enableObjectRetention=true&project=${projectId}` | Created resource |
| 3 | `CREATE` | `GET` `200` | `/storage/v1/b/`<br>`storagebucket-sample-${uniqueId}` | Post-create read (matches `create.yaml`) |
| 4 | `UPDATE` | `PATCH` `200` | `/storage/v1/b/`<br>`storagebucket-sample-${uniqueId}` | Updated resource (`PATCH`) |
| 5 | `UPDATE` | `GET` `200` | `/storage/v1/b/`<br>`storagebucket-sample-${uniqueId}` | Post-update read (matches `update.yaml`) |
| 6 | `DELETE` | `GET` `200` | `/storage/v1/b/storagebucket-sample-${uniqueId}/`<br>`o`<br>`?versions=true` | Pre-delete read |
| 7 | `DELETE` | `DELETE` `204` | `/storage/v1/b/`<br>`storagebucket-sample-${uniqueId}` | Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 1/1 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_storagebucketobjectretention.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`204 No Content`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
