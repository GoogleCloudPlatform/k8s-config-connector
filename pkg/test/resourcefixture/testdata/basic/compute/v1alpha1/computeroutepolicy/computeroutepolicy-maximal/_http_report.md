# HTTP Lifecycle Report: `computeroutepolicy-maximal`

- **Primary Resource:** `ComputeRoutePolicy` (`compute.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `computeroutepolicy-${uniqueId}`
- **Source Log:** `_http.log` (23 total HTTP entries, 14 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:73f27bd029ca766d`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.description` | **from:** `"Maximal route policy description"`<br>**to:** `"Updated maximal route policy description"` | Yes (#13 `POST`) | Yes |
| `spec.terms` | **from:** `[{"actions": [{"description": "Accept route", "expression": "...`<br>**to:** `[{"actions": [{"description": "Accept route updated", "expres...` | Yes (#13 `POST`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `ComputeNetwork` | 7 | `CREATE`, `DELETE` |
| `ComputeRouter` | 7 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 9 | `CREATE` | `GET` `400` | `.../regions/us-central1/routers/${routerID}/`<br>`getRoutePolicy`<br>`?policy=computeroutepolicy-${uniqueId}` | Pre-create read |
| 10 | `CREATE` | `POST` `200` | `.../regions/us-central1/routers/${routerID}/`<br>`updateRoutePolicy` | LRO: UpdateRoutePolicy -> done (#11)<br>Created resource |
| 12 | `CREATE` | `GET` `200` | `.../regions/us-central1/routers/${routerID}/`<br>`getRoutePolicy`<br>`?policy=computeroutepolicy-${uniqueId}` | Post-create read (matches `create.yaml`) |
| 13 | `UPDATE` | `POST` `200` | `.../regions/us-central1/routers/${routerID}/`<br>`updateRoutePolicy` | LRO: UpdateRoutePolicy -> done (#14)<br>Updated resource (`POST`) |
| 15 | `UPDATE` | `GET` `200` | `.../regions/us-central1/routers/${routerID}/`<br>`getRoutePolicy`<br>`?policy=computeroutepolicy-${uniqueId}` | Post-update read (matches `update.yaml`) |
| 16 | `DELETE` | `POST` `200` | `.../regions/us-central1/routers/${routerID}/`<br>`deleteRoutePolicy`<br>`?policy=computeroutepolicy-${uniqueId}` | LRO: DeleteRoutePolicy -> done (#17)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 2/2 mutated fields from `update.yaml` sent in `UPDATE` phase (`POST`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_computeroutepolicy-maximal.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
