# HTTP Lifecycle Report: `storagebucketbackend`

- **Primary Resource:** `NetworkServicesHTTPRoute` (`networkservices.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `httproute-storage-${uniqueId}`
- **Source Log:** `_http.log` (23 total HTTP entries, 14 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:8587bd9917cc155f`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.description` | **from:** *(unset)*<br>**to:** `"Updated description"` | Yes (#12 `PATCH`) | Yes |
| `spec.hostnames` | **from:** `["storage.example.com"]`<br>**to:** `["storage.example.com", "www.storage.example.com"]` | Yes (#12 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `NetworkServicesMesh` | 8 | `CREATE`, `DELETE` |
| `StorageBucket` | 6 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 8 | `CREATE` | `GET` `404` | `.../locations/global/httpRoutes/`<br>`httproute-storage-${uniqueId}` | Pre-create existence check |
| 9 | `CREATE` | `POST` `200` | `.../locations/global/httpRoutes`<br>`?httpRouteId=httproute-storage-${uniqueId}` | LRO: create -> done (#10)<br>Created resource |
| 11 | `UPDATE` | `GET` `200` | `.../locations/global/httpRoutes/`<br>`httproute-storage-${uniqueId}` | Pre-update read |
| 12 | `UPDATE` | `PATCH` `200` | `.../locations/global/httpRoutes/`<br>`httproute-storage-${uniqueId}` | LRO: update -> done (#13)<br>updateMask: description, hostnames |
| 14 | `DELETE` | `GET` `200` | `.../locations/global/httpRoutes/`<br>`httproute-storage-${uniqueId}` | Pre-delete read |
| 15 | `DELETE` | `DELETE` `200` | `.../locations/global/httpRoutes/`<br>`httproute-storage-${uniqueId}` | LRO: delete -> done (#16)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 2/2 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_storagebucketbackend.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
