# HTTP Lifecycle Report: `notebooksexecution-dataproc`

- **Primary Resource:** `NotebooksExecution` (`notebooks.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `notebooksexec-dp-${uniqueId}`
- **Source Log:** `_http.log` (78 total HTTP entries, 51 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:748df7d44c39bf20`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

_No `update.yaml` in this fixture._

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `DataprocCluster` | 22 | `CREATE`, `DELETE` |
| `IAMPolicy` | 17 | `CREATE`, `DELETE` |
| `IAMServiceAccount` | 6 | `CREATE`, `DELETE` |
| `StorageBucket` | 6 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 21 | `CREATE` | `GRPC` `404` | `/google.cloud.notebooks.v1.NotebookService/`<br>`GetExecution` | Pre-create existence check |
| 22 | `CREATE` | `GRPC` `200` | `/google.cloud.notebooks.v1.NotebookService/`<br>`CreateExecution` | LRO: create -> error (#24)<br>Created resource |
| 25 | `CREATE` | `GRPC` `404` | `/google.cloud.notebooks.v1.NotebookService/`<br>`GetExecution` | Post-create eventual-consistency poll |
| 26 | `CREATE` | `GRPC` `200` | `/google.cloud.notebooks.v1.NotebookService/`<br>`CreateExecution` | LRO: create -> error (#28)<br>Composite create follow-up (`GRPC`) |
| 29 | `CREATE` | `GRPC` `404` | `/google.cloud.notebooks.v1.NotebookService/`<br>`GetExecution` | Post-create eventual-consistency poll |
| 30 | `CREATE` | `GRPC` `200` | `/google.cloud.notebooks.v1.NotebookService/`<br>`CreateExecution` | LRO: create -> error (#32)<br>Composite create follow-up (`GRPC`) |
| 34 | `CREATE` | `GRPC` `404` | `/google.cloud.notebooks.v1.NotebookService/`<br>`GetExecution` | Post-create eventual-consistency poll |
| 35 | `CREATE` | `GRPC` `200` | `/google.cloud.notebooks.v1.NotebookService/`<br>`CreateExecution` | LRO: create -> error (#36)<br>Composite create follow-up (`GRPC`) |
| 38 | `CREATE` | `GRPC` `404` | `/google.cloud.notebooks.v1.NotebookService/`<br>`GetExecution` | Post-create eventual-consistency poll |
| 39 | `CREATE` | `GRPC` `200` | `/google.cloud.notebooks.v1.NotebookService/`<br>`CreateExecution` | LRO: create -> error (#40)<br>Composite create follow-up (`GRPC`) |
| 42 | `CREATE` | `GRPC` `404` | `/google.cloud.notebooks.v1.NotebookService/`<br>`GetExecution` | Post-create eventual-consistency poll |
| 43 | `CREATE` | `GRPC` `200` | `/google.cloud.notebooks.v1.NotebookService/`<br>`CreateExecution` | LRO: create -> error (#44)<br>Composite create follow-up (`GRPC`) |
| 47 | `CREATE` | `GRPC` `404` | `/google.cloud.notebooks.v1.NotebookService/`<br>`GetExecution` | Post-create eventual-consistency poll |
| 48 | `CREATE` | `GRPC` `200` | `/google.cloud.notebooks.v1.NotebookService/`<br>`CreateExecution` | LRO: create -> error (#49)<br>Composite create follow-up (`GRPC`) |
| 52 | `CREATE` | `GRPC` `404` | `/google.cloud.notebooks.v1.NotebookService/`<br>`GetExecution` | Post-create eventual-consistency poll |
| 53 | `CREATE` | `GRPC` `200` | `/google.cloud.notebooks.v1.NotebookService/`<br>`CreateExecution` | LRO: create -> done (#54)<br>Composite create follow-up (`GRPC`) |
| 55 | `DELETE` | `GRPC` `200` | `/google.cloud.notebooks.v1.NotebookService/`<br>`GetExecution` | Pre-delete read |
| 56 | `DELETE` | `GRPC` `200` | `/google.cloud.notebooks.v1.NotebookService/`<br>`DeleteExecution` | LRO: delete -> done (#57)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created via composite create (8 mutation RPCs) and post-create state matches `create.yaml`.
- [x] **V2 (Update):** N/A (no `update.yaml` in fixture).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_notebooksexecution-dataproc.golden.yaml` match `create.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
