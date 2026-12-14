# HTTP Lifecycle Report: `firestoredatabase-extended`

- **Primary Resource:** `FirestoreDatabase` (`firestore.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `firestoredatabase-${uniqueId}`
- **Source Log:** `_http.log` (7 total HTTP entries, 0 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:0851d99997d75fa5`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.deleteProtectionState` | **from:** `"DELETE_PROTECTION_ENABLED"`<br>**to:** `"DELETE_PROTECTION_DISABLED"` | Yes (#4 `PATCH`) | Yes |
| `spec.firestoreDataAccessMode` | **from:** `"DATA_ACCESS_MODE_DISABLED"`<br>**to:** `"DATA_ACCESS_MODE_ENABLED"` | Yes (#4 `PATCH`) | Yes |
| `spec.`<br>`.mongodbCompatibleDataAccessMode` | **from:** `"DATA_ACCESS_MODE_ENABLED"`<br>**to:** `"DATA_ACCESS_MODE_DISABLED"` | Yes (#4 `PATCH`) | Yes |
| `spec.`<br>`.pointInTimeRecoveryEnablement` | **from:** `"POINT_IN_TIME_RECOVERY_DISABLED"`<br>**to:** `"POINT_IN_TIME_RECOVERY_ENABLED"` | Yes (#4 `PATCH`) | Yes |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 1 | `CREATE` | `GET` `404` | `.../databases/`<br>`firestoredatabase-${uniqueId}` | Pre-create existence check |
| 2 | `CREATE` | `POST` `200` | `.../databases`<br>`?databaseId=firestoredatabase-${uniqueId}` | LRO: create -> done (sync)<br>Created resource |
| 3 | `CREATE` | `GET` `200` | `.../databases/`<br>`firestoredatabase-${uniqueId}` | Post-create read (matches `create.yaml`) |
| 4 | `UPDATE` | `PATCH` `200` | `.../databases/`<br>`firestoredatabase-${uniqueId}` | LRO: update -> done (sync)<br>updateMask: pointInTimeRecoveryEnablement, deleteProtectionState, firestoreDataAccessMode, mongodbCompatibleDataAccessMode |
| 5 | `UPDATE` | `GET` `200` | `.../databases/`<br>`firestoredatabase-${uniqueId}` | Post-update read (matches `update.yaml`) |
| 6 | `DELETE` | `DELETE` `200` | `.../databases/`<br>`firestoredatabase-${uniqueId}`<br>`?etag=abcdef0123A` | LRO: delete -> done (#7)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 4/4 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_firestoredatabase-extended.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
