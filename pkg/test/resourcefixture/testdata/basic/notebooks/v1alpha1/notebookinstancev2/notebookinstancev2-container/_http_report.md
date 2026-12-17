# HTTP Lifecycle Report: `notebookinstancev2-container`

- **Primary Resource:** `NotebookInstanceV2` (`notebooks.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `ni2-container-${uniqueId}`
- **Source Log:** `_http.log` (9 total HTTP entries, 0 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:b0e95a4947f0e844`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.gceSetup.metadata.`<br>`.notebook-updated-metadata` | **from:** *(unset)*<br>**to:** `"true"` | Yes (#5 `GRPC`) | Yes |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 1 | `CREATE` | `GRPC` `404` | `/google.cloud.notebooks.v2.NotebookService/`<br>`GetInstance` | Pre-create existence check |
| 2 | `CREATE` | `GRPC` `200` | `/google.cloud.notebooks.v2.NotebookService/`<br>`CreateInstance` | LRO: create -> done (#3)<br>Created resource |
| 4 | `UPDATE` | `GRPC` `200` | `/google.cloud.notebooks.v2.NotebookService/`<br>`GetInstance` | Pre-update read |
| 5 | `UPDATE` | `GRPC` `200` | `/google.cloud.notebooks.v2.NotebookService/`<br>`UpdateInstance` | LRO: update -> done (#6)<br>updateMask: gceSetup.metadata |
| 7 | `DELETE` | `GRPC` `200` | `/google.cloud.notebooks.v2.NotebookService/`<br>`GetInstance` | Pre-delete read |
| 8 | `DELETE` | `GRPC` `200` | `/google.cloud.notebooks.v2.NotebookService/`<br>`DeleteInstance` | LRO: delete -> done (#9)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 1/1 mutated fields from `update.yaml` sent in `UPDATE` phase (`GRPC` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_notebookinstancev2-container.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
