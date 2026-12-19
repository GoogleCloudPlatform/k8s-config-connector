# HTTP Lifecycle Report: `firestoreindex`

- **Primary Resource:** `FirestoreIndex` (`firestore.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `firestoreindex-${uniqueId}`
- **Source Log:** `_http.log` (10 total HTTP entries, 6 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:e5dec1b4a9b76f0f`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

_No `update.yaml` in this fixture._

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `FirestoreDatabase` | 6 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 4 | `CREATE` | `POST` `200` | `.../databases/firestoredatabase-${uniqueId}/collectionGroups/sample-collection-${uniqueId}/`<br>`indexes` | LRO: create -> done (#5)<br>Created resource |
| 6 | `DELETE` | `GET` `200` | `.../databases/firestoredatabase-${uniqueId}/collectionGroups/sample-collection-${uniqueId}/indexes/`<br>`${indexID}` | Pre-delete read |
| 7 | `DELETE` | `DELETE` `200` | `.../databases/firestoredatabase-${uniqueId}/collectionGroups/sample-collection-${uniqueId}/indexes/`<br>`${indexID}` | Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** N/A (no `update.yaml` in fixture).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_firestoreindex.golden.yaml` match `create.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
