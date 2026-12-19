# HTTP Lifecycle Report: `tagslocationtagbinding_runjob`

- **Primary Resource:** `TagsLocationTagBinding` (`tags.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `tagstagbinding-runjob-${uniqueId}`
- **Source Log:** `_http.log` (23 total HTTP entries, 19 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:cd99c46a933e4b58`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

_No `update.yaml` in this fixture._

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `Project` | 1 | `CREATE` |
| `RunJob` | 6 | `CREATE`, `DELETE` |
| `TagsTagKey` | 6 | `CREATE`, `DELETE` |
| `TagsTagValue` | 6 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 10 | `CREATE` | `POST` `200` | `/v3/tagBindings` | LRO: create -> done (sync)<br>Created resource |
| 11 | `CREATE` | `GET` `200` | `/v3/tagBindings`<br>`?parent=//run.googleapis.com/projects/${projectId}/locations/us-central1/jobs/${jobID}` | Post-create read (matches `create.yaml`) |
| 13 | `DELETE` | `GET` `200` | `/v3/tagBindings`<br>`?parent=//run.googleapis.com/projects/${projectId}/locations/us-central1/jobs/${jobID}` | Pre-delete read |
| 14 | `DELETE` | `DELETE` `200` | `/v3/tagBindings/%252F%252Frun.googleapis.com%252Fprojects%252F${projectNumber}%252Flocations%252Fus-central1%252Fjobs%252F${jobID}/tagValues/`<br>`${tagValueID}` | LRO: delete -> done (sync)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** N/A (no `update.yaml` in fixture).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_tagslocationtagbinding_runjob.golden.yaml` match `create.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
