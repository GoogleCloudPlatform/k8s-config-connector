# HTTP Lifecycle Report: `computeinterconnect-maximal`

- **Primary Resource:** `ComputeInterconnect` (`compute.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `computeinterconnect-maximal-${uniqueId}`
- **Source Log:** `_http.log` (9 total HTTP entries, 0 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:88b6fa27e1158468`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

_No `update.yaml` in this fixture._

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 1 | `CREATE` | `GET` `404` | `.../global/interconnects/`<br>`${interconnectID}` | Pre-create existence check |
| 2 | `CREATE` | `POST` `200` | `.../global/interconnects` | LRO: insert -> done (#3)<br>Created resource |
| 4 | `CREATE` | `GET` `200` | `.../global/interconnects/`<br>`${interconnectID}` | Post-create read (matches `create.yaml`) |
| 5 | `CREATE` | `POST` `200` | `.../global/interconnects/${interconnectID}/`<br>`setLabels` | LRO: setLabels -> done (#6)<br>Composite create follow-up (`POST`) |
| 7 | `CREATE` | `GET` `200` | `.../global/interconnects/`<br>`${interconnectID}` | Post-create read (matches `create.yaml`) |
| 8 | `DELETE` | `DELETE` `200` | `.../global/interconnects/`<br>`${interconnectID}` | LRO: delete -> done (#9)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created via composite create (2 mutation RPCs) and post-create state matches `create.yaml`.
- [x] **V2 (Update):** N/A (no `update.yaml` in fixture).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_computeinterconnect-maximal.golden.yaml` match `create.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
