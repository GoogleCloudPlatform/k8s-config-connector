# HTTP Lifecycle Report: `firestoredatabase-cmek`

- **Primary Resource:** `FirestoreDatabase` (`firestore.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `firestoredatabase-cmek-${uniqueId}`
- **Source Log:** `_http.log` (21 total HTTP entries, 16 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:9a7bb8a54c760fdc`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

_No `update.yaml` in this fixture._

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `KMSCryptoKey` | 12 | `CREATE`, `DELETE` |
| `KMSKeyRing` | 4 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 10 | `CREATE` | `GET` `404` | `.../databases/`<br>`firestoredatabase-cmek-${uniqueId}` | Pre-create existence check |
| 11 | `CREATE` | `POST` `200` | `.../databases`<br>`?databaseId=firestoredatabase-cmek-${uniqueId}` | LRO: create -> done (sync)<br>Created resource |
| 12 | `CREATE` | `GET` `200` | `.../databases/`<br>`firestoredatabase-cmek-${uniqueId}` | Post-create read (matches `create.yaml`) |
| 13 | `DELETE` | `DELETE` `200` | `.../databases/`<br>`firestoredatabase-cmek-${uniqueId}`<br>`?etag=abcdef0123A` | LRO: delete -> done (#14)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** N/A (no `update.yaml` in fixture).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_firestoredatabase-cmek.golden.yaml` match `create.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
