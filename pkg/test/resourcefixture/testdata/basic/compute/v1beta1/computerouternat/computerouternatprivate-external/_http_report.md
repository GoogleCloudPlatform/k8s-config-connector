# HTTP Lifecycle Report: `computerouternatprivate-external`

- **Primary Resource:** `ComputeRouterNAT` (`compute.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `computerouternat-${uniqueId}`
- **Source Log:** `_http.log` (44 total HTTP entries, 36 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:dc891265c2b1568d`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.icmpIdleTimeoutSec` | **from:** *(unset)*<br>**to:** `60` | Yes (#25 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `ComputeNetwork` | 13 | `CREATE`, `DELETE` |
| `ComputeRouter` | 8 | `CREATE`, `DELETE` |
| `ComputeSubnetwork` | 15 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 22 | `CREATE` | `PATCH` `200` | `.../regions/europe-west4/routers/`<br>`${routerID}` | LRO: patch -> done (#23)<br>Created resource |
| 24 | `CREATE` | `GET` `200` | `.../regions/europe-west4/routers/`<br>`${routerID}` | Post-create read (matches `create.yaml`) |
| 25 | `UPDATE` | `PATCH` `200` | `.../regions/europe-west4/routers/`<br>`${routerID}` | LRO: patch -> done (#26)<br>Updated resource (`PATCH`) |
| 27 | `UPDATE` | `GET` `200` | `.../regions/europe-west4/routers/`<br>`${routerID}` | Post-update read (matches `update.yaml`) |
| 28 | `DELETE` | `PUT` `200` | `.../regions/europe-west4/routers/`<br>`${routerID}` | LRO: update -> done (#29)<br>Teardown (`PUT`) |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 1/1 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_computerouternatprivate-external.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** No `DELETE` RPC required (resource is non-deletable or configured with abandon deletion policy).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
