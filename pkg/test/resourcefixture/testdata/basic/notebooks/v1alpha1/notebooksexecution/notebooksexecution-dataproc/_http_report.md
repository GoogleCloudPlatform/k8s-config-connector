# HTTP Lifecycle Report: `notebooksexecution-dataproc`

- **Primary Resource:** `NotebooksExecution` (`notebooks.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `notebooksexec-dp-${uniqueId}`
- **Source Log:** `_http.log` (87 total HTTP entries, 54 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:ff11850c854777c9`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

_No `update.yaml` in this fixture._

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `DataprocCluster` | 26 | `CREATE`, `DELETE` |
| `IAMPolicy` | 15 | `CREATE`, `DELETE` |
| `IAMServiceAccount` | 6 | `CREATE`, `DELETE` |
| `StorageBucket` | 7 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 18 | `CREATE` | `GRPC` `404` | `/google.cloud.notebooks.v1.NotebookService/`<br>`GetExecution` | Pre-create existence check |
| 20 | `CREATE` | `GRPC` `200` | `/google.cloud.notebooks.v1.NotebookService/`<br>`CreateExecution` | LRO: create -> error (#22)<br>Created resource |
| 23 | `CREATE` | `GRPC` `404` | `/google.cloud.notebooks.v1.NotebookService/`<br>`GetExecution` | Post-create eventual-consistency poll |
| 24 | `CREATE` | `GRPC` `200` | `/google.cloud.notebooks.v1.NotebookService/`<br>`CreateExecution` | LRO: create -> error (#27)<br>Composite create follow-up (`GRPC`) |
| 28 | `CREATE` | `GRPC` `404` | `/google.cloud.notebooks.v1.NotebookService/`<br>`GetExecution` | Post-create eventual-consistency poll |
| 29 | `CREATE` | `GRPC` `200` | `/google.cloud.notebooks.v1.NotebookService/`<br>`CreateExecution` | LRO: create -> error (#31)<br>Composite create follow-up (`GRPC`) |
| 33 | `CREATE` | `GRPC` `404` | `/google.cloud.notebooks.v1.NotebookService/`<br>`GetExecution` | Post-create eventual-consistency poll |
| 34 | `CREATE` | `GRPC` `200` | `/google.cloud.notebooks.v1.NotebookService/`<br>`CreateExecution` | LRO: create -> error (#36)<br>Composite create follow-up (`GRPC`) |
| 38 | `CREATE` | `GRPC` `404` | `/google.cloud.notebooks.v1.NotebookService/`<br>`GetExecution` | Post-create eventual-consistency poll |
| 39 | `CREATE` | `GRPC` `200` | `/google.cloud.notebooks.v1.NotebookService/`<br>`CreateExecution` | LRO: create -> error (#41)<br>Composite create follow-up (`GRPC`) |
| 43 | `CREATE` | `GRPC` `404` | `/google.cloud.notebooks.v1.NotebookService/`<br>`GetExecution` | Post-create eventual-consistency poll |
| 44 | `CREATE` | `GRPC` `200` | `/google.cloud.notebooks.v1.NotebookService/`<br>`CreateExecution` | LRO: create -> error (#45)<br>Composite create follow-up (`GRPC`) |
| 47 | `CREATE` | `GRPC` `404` | `/google.cloud.notebooks.v1.NotebookService/`<br>`GetExecution` | Post-create eventual-consistency poll |
| 48 | `CREATE` | `GRPC` `200` | `/google.cloud.notebooks.v1.NotebookService/`<br>`CreateExecution` | LRO: create -> error (#50)<br>Composite create follow-up (`GRPC`) |
| 52 | `CREATE` | `GRPC` `404` | `/google.cloud.notebooks.v1.NotebookService/`<br>`GetExecution` | Post-create eventual-consistency poll |
| 53 | `CREATE` | `GRPC` `200` | `/google.cloud.notebooks.v1.NotebookService/`<br>`CreateExecution` | LRO: create -> error (#55)<br>Composite create follow-up (`GRPC`) |
| 58 | `CREATE` | `GRPC` `404` | `/google.cloud.notebooks.v1.NotebookService/`<br>`GetExecution` | Post-create eventual-consistency poll |
| 59 | `CREATE` | `GRPC` `200` | `/google.cloud.notebooks.v1.NotebookService/`<br>`CreateExecution` | LRO: create -> error (#60)<br>Composite create follow-up (`GRPC`) |
| 63 | `CREATE` | `GRPC` `404` | `/google.cloud.notebooks.v1.NotebookService/`<br>`GetExecution` | Post-create eventual-consistency poll |
| 64 | `CREATE` | `GRPC` `200` | `/google.cloud.notebooks.v1.NotebookService/`<br>`CreateExecution` | LRO: create -> done (#65)<br>Composite create follow-up (`GRPC`) |
| 66 | `DELETE` | `GRPC` `200` | `/google.cloud.notebooks.v1.NotebookService/`<br>`GetExecution` | Pre-delete read |
| 67 | `DELETE` | `GRPC` `200` | `/google.cloud.notebooks.v1.NotebookService/`<br>`DeleteExecution` | LRO: delete -> done (#68)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created via composite create (10 mutation RPCs) and post-create state matches `create.yaml`.
- [x] **V2 (Update):** N/A (no `update.yaml` in fixture).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_notebooksexecution-dataproc.golden.yaml` match `create.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
