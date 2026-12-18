# HTTP Lifecycle Report: `securesourcemanagerhook-minimal`

- **Primary Resource:** `SecureSourceManagerHook` (`securesourcemanager.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `ssmhook-minimal-${uniqueId}`
- **Source Log:** `_http.log` (17 total HTTP entries, 11 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:ee321d563f40b8ce`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.disabled` | **from:** *(unset)*<br>**to:** `true` | Yes (#10 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `Project` | 1 | `CREATE` |
| `SecureSourceManagerInstance` | 6 | `CREATE`, `DELETE` |
| `SecureSourceManagerRepository` | 4 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 7 | `CREATE` | `GET` `404` | `.../locations/us-central1/repositories/ssmrepository-dep-${uniqueId}/hooks/`<br>`ssmhook-minimal-${uniqueId}` | Pre-create existence check |
| 8 | `CREATE` | `POST` `200` | `.../locations/us-central1/repositories/ssmrepository-dep-${uniqueId}/`<br>`hooks`<br>`?hookId=ssmhook-minimal-${uniqueId}` | LRO: create -> done (sync)<br>Created resource |
| 9 | `UPDATE` | `GET` `200` | `.../locations/us-central1/repositories/ssmrepository-dep-${uniqueId}/hooks/`<br>`ssmhook-minimal-${uniqueId}` | Pre-update read |
| 10 | `UPDATE` | `PATCH` `200` | `.../locations/us-central1/repositories/ssmrepository-dep-${uniqueId}/hooks/`<br>`ssmhook-minimal-${uniqueId}` | LRO: update -> done (sync)<br>updateMask: disabled |
| 11 | `DELETE` | `GET` `200` | `.../locations/us-central1/repositories/ssmrepository-dep-${uniqueId}/hooks/`<br>`ssmhook-minimal-${uniqueId}` | Pre-delete read |
| 12 | `DELETE` | `DELETE` `200` | `.../locations/us-central1/repositories/ssmrepository-dep-${uniqueId}/hooks/`<br>`ssmhook-minimal-${uniqueId}` | LRO: delete -> done (sync)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 1/1 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_securesourcemanagerhook-minimal.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
