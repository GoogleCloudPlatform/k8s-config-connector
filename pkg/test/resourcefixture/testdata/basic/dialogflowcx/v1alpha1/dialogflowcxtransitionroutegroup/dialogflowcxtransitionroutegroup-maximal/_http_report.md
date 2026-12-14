# HTTP Lifecycle Report: `dialogflowcxtransitionroutegroup-maximal`

- **Primary Resource:** `DialogflowCXTransitionRouteGroup` (`dialogflowcx.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `dialogflowcxtransitionroutegroup-${uniqueId}`
- **Source Log:** `_http.log` (9 total HTTP entries, 4 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:9f995aff3ecd9961`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.displayName` | **from:** `"trg-max-${uniqueId}"`<br>**to:** `"trg-maxupd-${uniqueId}"` | Yes (#5 `PATCH`) | Yes |
| `spec.transitionRoutes` | **from:** `[{"condition": "$session.params.user_type = \"regular\"", "de...`<br>**to:** `[{"condition": "$session.params.user_type = \"admin\"", "desc...` | Yes (#5 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `DialogflowCXAgent` | 4 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 3 | `CREATE` | `POST` `200` | `.../locations/global/agents/e9736e71-9791-4b67-8ac4-5acbf390f431/`<br>`transitionRouteGroups` | Created resource |
| 4 | `UPDATE` | `GET` `200` | `.../locations/global/agents/e9736e71-9791-4b67-8ac4-5acbf390f431/transitionRouteGroups/`<br>`30d40cdc-9349-4b41-90c6-2783389f09b3` | Pre-update read |
| 5 | `UPDATE` | `PATCH` `200` | `.../locations/global/agents/e9736e71-9791-4b67-8ac4-5acbf390f431/transitionRouteGroups/`<br>`30d40cdc-9349-4b41-90c6-2783389f09b3` | updateMask: displayName, transitionRoutes |
| 6 | `DELETE` | `GET` `200` | `.../locations/global/agents/e9736e71-9791-4b67-8ac4-5acbf390f431/transitionRouteGroups/`<br>`30d40cdc-9349-4b41-90c6-2783389f09b3` | Pre-delete read |
| 7 | `DELETE` | `DELETE` `200` | `.../locations/global/agents/e9736e71-9791-4b67-8ac4-5acbf390f431/transitionRouteGroups/`<br>`30d40cdc-9349-4b41-90c6-2783389f09b3` | Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 2/2 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_dialogflowcxtransitionroutegroup-maximal.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
