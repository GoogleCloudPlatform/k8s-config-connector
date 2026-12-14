# HTTP Lifecycle Report: `globalcomputebackendserviceservicelbpolicy`

- **Primary Resource:** `ComputeBackendService` (`compute.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `computebackendservice-${uniqueId}`
- **Source Log:** `_http.log` (21 total HTTP entries, 12 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:0c73c9c5672cc3eb`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.serviceLbPolicy` | **from:** `"//networkservices.googleapis.com/projects/${projectId}/locat...`<br>**to:** `"//networkservices.googleapis.com/projects/${projectId}/locat...` | Yes (#11 `PUT`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `NetworkServicesServiceLBPolicy` | 12 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 7 | `CREATE` | `GET` `404` | `.../global/backendServices/`<br>`${backendServiceID}` | Pre-create existence check |
| 8 | `CREATE` | `POST` `200` | `.../global/backendServices` | LRO: insert -> done (#9)<br>Created resource |
| 10 | `CREATE` | `GET` `200` | `.../global/backendServices/`<br>`${backendServiceID}` | Post-create read (matches `create.yaml`) |
| 11 | `UPDATE` | `PUT` `200` | `.../global/backendServices/`<br>`${backendServiceID}` | LRO: update -> done (#12)<br>Updated resource (`PUT`) |
| 13 | `UPDATE` | `GET` `200` | `.../global/backendServices/`<br>`${backendServiceID}` | Post-update read (matches `update.yaml`) |
| 14 | `DELETE` | `DELETE` `200` | `.../global/backendServices/`<br>`${backendServiceID}` | LRO: delete -> done (#15)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 1/1 mutated fields from `update.yaml` sent in `UPDATE` phase (`PUT`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_globalcomputebackendserviceservicelbpolicy.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
