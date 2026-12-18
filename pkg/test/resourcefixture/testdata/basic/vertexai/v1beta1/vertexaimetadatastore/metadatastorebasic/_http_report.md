# HTTP Lifecycle Report: `metadatastorebasic`

- **Primary Resource:** `VertexAIMetadataStore` (`vertexai.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `metadatastore${uniqueId}`
- **Source Log:** `_http.log` (7 total HTTP entries, 1 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:65aef58db0e60b02`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

_No `update.yaml` in this fixture._

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `Project` | 1 | `CREATE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 2 | `CREATE` | `GET` `404` | `.../locations/us-central1/metadataStores/`<br>`metadatastore${uniqueId}` | Pre-create existence check |
| 3 | `CREATE` | `POST` `200` | `.../locations/us-central1/`<br>`metadataStores`<br>`?metadataStoreId=metadatastore${uniqueId}` | LRO: create -> done (#4)<br>Created resource |
| 5 | `CREATE` | `GET` `200` | `.../locations/us-central1/metadataStores/`<br>`metadatastore${uniqueId}` | Post-create read (matches `create.yaml`) |
| 6 | `DELETE` | `GET` `200` | `.../locations/us-central1/metadataStores/`<br>`metadatastore${uniqueId}` | Pre-delete read |
| 7 | `DELETE` | `DELETE` `200` | `.../locations/us-central1/metadataStores/`<br>`metadatastore${uniqueId}` | LRO: delete -> done (sync)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** N/A (no `update.yaml` in fixture).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_metadatastorebasic.golden.yaml` match `create.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
