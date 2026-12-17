# HTTP Lifecycle Report: `dialogflowcxtransitionroutegroup-maximal`

- **Primary Resource:** `DialogflowCXTransitionRouteGroup` (`dialogflowcx.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `dialogflowcxtransitionroutegroup-${uniqueId}`
- **Source Log:** `_http.log` (8 total HTTP entries, 3 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:3e7be388685ea4b4`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.displayName` | **from:** `"trg-max-${uniqueId}"`<br>**to:** `"trg-maxupd-${uniqueId}"` | Yes (#4 `PATCH`) | Yes |
| `spec.transitionRoutes` | **from:** `[{"condition": "$session.params.user_type = \"regular\"", "de...`<br>**to:** `[{"condition": "$session.params.user_type = \"admin\"", "desc...` | Yes (#4 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `DialogflowCXAgent` | 3 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 2 | `CREATE` | `POST` `200` | `.../locations/global/agents/c2c6d5d1-1141-452e-99be-30bffa839d19/`<br>`transitionRouteGroups` | Created resource |
| 3 | `UPDATE` | `GET` `200` | `.../locations/global/agents/c2c6d5d1-1141-452e-99be-30bffa839d19/transitionRouteGroups/`<br>`12795d74-5731-45dc-9e14-bd3830f85401` | Pre-update read |
| 4 | `UPDATE` | `PATCH` `200` | `.../locations/global/agents/c2c6d5d1-1141-452e-99be-30bffa839d19/transitionRouteGroups/`<br>`12795d74-5731-45dc-9e14-bd3830f85401` | updateMask: displayName, transitionRoutes |
| 5 | `DELETE` | `GET` `200` | `.../locations/global/agents/c2c6d5d1-1141-452e-99be-30bffa839d19/transitionRouteGroups/`<br>`12795d74-5731-45dc-9e14-bd3830f85401` | Pre-delete read |
| 6 | `DELETE` | `DELETE` `200` | `.../locations/global/agents/c2c6d5d1-1141-452e-99be-30bffa839d19/transitionRouteGroups/`<br>`12795d74-5731-45dc-9e14-bd3830f85401` | Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 2/2 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_dialogflowcxtransitionroutegroup-maximal.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
