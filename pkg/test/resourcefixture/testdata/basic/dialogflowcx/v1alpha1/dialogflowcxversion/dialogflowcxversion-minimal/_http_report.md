# HTTP Lifecycle Report: `dialogflowcxversion-minimal`

- **Primary Resource:** `DialogflowCXVersion` (`dialogflowcx.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `dialogflowcxversion-minimal-${uniqueId}`
- **Source Log:** `_http.log` (10 total HTTP entries, 4 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:a45e4559ad3e8ef5`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.description` | **from:** *(unset)*<br>**to:** `"Updated minimal version"` | Yes (#6 `PATCH`) | Yes |
| `spec.displayName` | **from:** `"min-v1-${uniqueId}"`<br>**to:** `"min-v1-upd-${uniqueId}"` | Yes (#6 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `DialogflowCXFlow` | 4 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 3 | `CREATE` | `POST` `200` | `.../locations/global/agents/4888fac5-5f1c-401e-a5e2-fe19d1f0bebf/flows/a672cbc7-bf46-4d32-a135-4a6863c2c40a/`<br>`versions` | LRO: create -> done (#4)<br>Created resource |
| 5 | `UPDATE` | `GET` `200` | `.../locations/global/agents/4888fac5-5f1c-401e-a5e2-fe19d1f0bebf/flows/a672cbc7-bf46-4d32-a135-4a6863c2c40a/versions/`<br>`1` | Pre-update read |
| 6 | `UPDATE` | `PATCH` `200` | `.../locations/global/agents/4888fac5-5f1c-401e-a5e2-fe19d1f0bebf/flows/a672cbc7-bf46-4d32-a135-4a6863c2c40a/versions/`<br>`1` | updateMask: description, displayName |
| 7 | `DELETE` | `GET` `200` | `.../locations/global/agents/4888fac5-5f1c-401e-a5e2-fe19d1f0bebf/flows/a672cbc7-bf46-4d32-a135-4a6863c2c40a/versions/`<br>`1` | Pre-delete read |
| 8 | `DELETE` | `DELETE` `200` | `.../locations/global/agents/4888fac5-5f1c-401e-a5e2-fe19d1f0bebf/flows/a672cbc7-bf46-4d32-a135-4a6863c2c40a/versions/`<br>`1` | Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 2/2 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_dialogflowcxversion-minimal.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
