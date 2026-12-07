# HTTP Lifecycle Report: `notebooksexecution-dataproc`

- **Primary Resource:** `NotebooksExecution` (`notebooks.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `notebooksexec-dp-${uniqueId}`
- **Source Log:** `_http.log` (40 total HTTP entries, 34 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:e6c7860307466927`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

_No `update.yaml` in this fixture._

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `DataprocCluster` | 8 | `CREATE`, `DELETE` |
| `IAMPolicy` | 15 | `CREATE`, `DELETE` |
| `IAMServiceAccount` | 5 | `CREATE`, `DELETE` |
| `StorageBucket` | 6 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 19 | `CREATE` | `GRPC` `404` | `/google.cloud.notebooks.v1.NotebookService/`<br>`GetExecution` | Pre-create existence check |
| 20 | `CREATE` | `GRPC` `200` | `/google.cloud.notebooks.v1.NotebookService/`<br>`CreateExecution` | LRO: create -> done (#21)<br>Created resource |
| 22 | `CREATE` | `GRPC` `200` | `/google.cloud.notebooks.v1.NotebookService/`<br>`GetExecution` | Post-create read (matches `create.yaml`) |
| 23 | `DELETE` | `GRPC` `200` | `/google.cloud.notebooks.v1.NotebookService/`<br>`DeleteExecution` | LRO: delete -> done (#24)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** N/A (no `update.yaml` in fixture).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_notebooksexecution-dataproc.golden.yaml` match `create.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
