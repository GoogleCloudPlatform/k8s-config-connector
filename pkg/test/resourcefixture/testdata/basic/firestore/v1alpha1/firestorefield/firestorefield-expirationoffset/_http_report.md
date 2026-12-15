# HTTP Lifecycle Report: `firestorefield-expirationoffset`

- **Primary Resource:** `FirestoreField` (`firestore.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `firestorefield-expirationoffset-${uniqueId} (resourceID: field123)`
- **Source Log:** `_http.log` (16 total HTTP entries, 6 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:e206c70a4b967d38`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.ttlConfig.enabled` | **from:** `true`<br>**to:** `false` | Yes (#8 `PATCH`) | Yes |
| `spec.ttlConfig.expirationOffset` | **from:** `"86400s"`<br>**to:** *(unset)* | Yes (#8 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `FirestoreDatabase` | 6 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 4 | `CREATE` | `GET` `200` | `.../databases/firestoredatabase-${uniqueId}/collectionGroups/my-collection/fields/`<br>`field123` | Pre-create read |
| 5 | `CREATE` | `PATCH` `200` | `.../databases/firestoredatabase-${uniqueId}/collectionGroups/my-collection/fields/`<br>`field123` | LRO: update -> done (#6)<br>Created resource |
| 7 | `UPDATE` | `GET` `200` | `.../databases/firestoredatabase-${uniqueId}/collectionGroups/my-collection/fields/`<br>`field123` | Pre-update read |
| 8 | `UPDATE` | `PATCH` `200` | `.../databases/firestoredatabase-${uniqueId}/collectionGroups/my-collection/fields/`<br>`field123` | LRO: update -> done (#9)<br>updateMask: ttlConfig |
| 10 | `DELETE` | `GET` `200` | `.../databases/firestoredatabase-${uniqueId}/collectionGroups/my-collection/fields/`<br>`field123` | Pre-delete read |
| 11 | `DELETE` | `PATCH` `200` | `.../databases/firestoredatabase-${uniqueId}/collectionGroups/my-collection/fields/`<br>`field123` | LRO: update -> done (#12)<br>Teardown (`PATCH`) |
| 13 | `DELETE` | `GET` `200` | `.../databases/firestoredatabase-${uniqueId}/collectionGroups/my-collection/fields/`<br>`field123` | Pre-delete read |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 2/2 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_firestorefield-expirationoffset.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** No `DELETE` RPC required (resource is non-deletable or configured with abandon deletion policy).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
