# HTTP Lifecycle Report: `ccinsightsissuemodel-minimal`

- **Primary Resource:** `CCInsightsIssueModel` (`contactcenterinsights.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `ccinsightsissuemodel-minimal-${uniqueId}`
- **Source Log:** `_http.log` (7 total HTTP entries, 0 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:68723e90ea302ae2`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.displayName` | **from:** `"Minimal Issue Model ${uniqueId}"`<br>**to:** `"Updated Minimal Issue Model ${uniqueId}"` | Yes (#4 `PATCH`) | Yes |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 1 | `CREATE` | `POST` `200` | `.../locations/us-central1/issueModels` | LRO: create -> done (#2)<br>Created resource |
| 3 | `UPDATE` | `GET` `200` | `.../locations/us-central1/issueModels/`<br>`${issueModelId}` | Pre-update read |
| 4 | `UPDATE` | `PATCH` `200` | `.../locations/us-central1/issueModels/`<br>`${issueModelId}` | updateMask: displayName |
| 5 | `DELETE` | `GET` `200` | `.../locations/us-central1/issueModels/`<br>`${issueModelId}` | Pre-delete read |
| 6 | `DELETE` | `DELETE` `200` | `.../locations/us-central1/issueModels/`<br>`${issueModelId}` | LRO: delete -> done (#7)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 1/1 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_ccinsightsissuemodel-minimal.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
