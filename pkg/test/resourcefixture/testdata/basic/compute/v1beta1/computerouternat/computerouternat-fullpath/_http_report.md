# HTTP Lifecycle Report: `computerouternat-fullpath`

- **Primary Resource:** `ComputeRouterNAT` (`compute.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `computerouternat-${uniqueId}`
- **Source Log:** `_http.log` (92 total HTTP entries, 88 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:ee2b6f92575aac4f`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.icmpIdleTimeoutSec` | **from:** *(unset)*<br>**to:** `40` | Yes (#82 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `ComputeNetwork` | 16 | `CREATE`, `DELETE` |
| `ComputeRouter` | 72 | `CREATE`, `UPDATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 79 | `CREATE` | `PATCH` `200` | `.../regions/us-west1/routers/`<br>`${routerID}` | LRO: patch -> done (#80)<br>Created resource |
| 82 | `UPDATE` | `PATCH` `200` | `.../regions/us-west1/routers/`<br>`${routerID}` | LRO: patch -> done (#83)<br>Updated resource (`PATCH`) |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 1/1 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_computerouternat-fullpath.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** No `DELETE` RPC required (resource is non-deletable or configured with abandon deletion policy).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
