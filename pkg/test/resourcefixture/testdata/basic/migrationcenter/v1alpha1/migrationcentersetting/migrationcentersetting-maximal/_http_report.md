# HTTP Lifecycle Report: `migrationcentersetting-maximal`

- **Primary Resource:** `MigrationCenterSetting` (`migrationcenter.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `migrationcentersetting-maximal-${uniqueId}`
- **Source Log:** `_http.log` (23 total HTTP entries, 14 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:857aeed9b64b5e82`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.preferenceSetRef` | **from:** `"prefset1-${uniqueId}"`<br>**to:** `"prefset2-${uniqueId}"` | Yes (#13 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `MigrationCenterPreferenceSet` | 14 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 9 | `CREATE` | `GET` `200` | `.../locations/us-central1/settings` | Pre-create read |
| 10 | `CREATE` | `PATCH` `200` | `.../locations/us-central1/settings` | LRO: update -> done (#11)<br>Created resource |
| 12 | `UPDATE` | `GET` `200` | `.../locations/us-central1/settings` | Pre-update read |
| 13 | `UPDATE` | `PATCH` `200` | `.../locations/us-central1/settings` | LRO: update -> done (#14)<br>updateMask: preferenceSet |
| 15 | `DELETE` | `GET` `200` | `.../locations/us-central1/settings` | Pre-delete read |
| 16 | `DELETE` | `PATCH` `200` | `.../locations/us-central1/settings` | LRO: update -> done (#17)<br>Teardown (`PATCH`) |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 1/1 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_migrationcentersetting-maximal.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** No `DELETE` RPC required (resource is non-deletable or configured with abandon deletion policy).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
