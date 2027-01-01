# HTTP Lifecycle Report: `zonalcomputeinstancegroupmanager-direct`

- **Primary Resource:** `ComputeInstanceGroupManager` (`compute.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `computeinstancegroupmanager-${uniqueId}`
- **Source Log:** `_http.log` (39 total HTTP entries, 18 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:02176587c4831ca6`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.statefulPolicy.`<br>`.preservedState.disks.disk-a.`<br>`.autoDelete` | **from:** `"ON_PERMANENT_INSTANCE_DELETION"`<br>**to:** `"NEVER"` | Yes (#29 `PATCH`) | Yes |
| `spec.targetSize` | **from:** `3`<br>**to:** `4` | Yes (#29 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `ComputeHealthCheck` | 7 | `CREATE`, `DELETE` |
| `ComputeInstanceTemplate` | 7 | `CREATE`, `DELETE` |
| `ComputeNetwork` | 4 | `CREATE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 10 | `CREATE` | `GET` `404` | `.../global/images/debian-12` | Pre-create existence check |
| 11 | `CREATE` | `GET` `200` | `.../global/images/family/debian-12` | Pre-create read |
| 12 | `CREATE` | `GET` `404` | `.../global/images/debian-12` | Pre-create existence check |
| 13 | `CREATE` | `GET` `200` | `.../global/images/family/debian-12` | Pre-create read |
| 14 | `CREATE` | `GET` `404` | `.../global/images/debian-12` | Pre-create existence check |
| 15 | `CREATE` | `GET` `200` | `.../global/images/family/debian-12` | Pre-create read |
| 19 | `CREATE` | `GET` `404` | `.../global/images/debian-12` | Pre-create existence check |
| 20 | `CREATE` | `GET` `200` | `.../global/images/family/debian-12` | Pre-create read |
| 21 | `CREATE` | `GET` `404` | `.../global/images/debian-12` | Pre-create existence check |
| 22 | `CREATE` | `GET` `200` | `.../global/images/family/debian-12` | Pre-create read |
| 23 | `CREATE` | `GET` `404` | `.../global/images/debian-12` | Pre-create existence check |
| 24 | `CREATE` | `GET` `200` | `.../global/images/family/debian-12` | Pre-create read |
| 25 | `CREATE` | `GET` `404` | `.../zones/us-central1-a/instanceGroupManagers/`<br>`${instanceGroupManagerID}` | Pre-create existence check |
| 26 | `CREATE` | `POST` `200` | `.../zones/us-central1-a/`<br>`instanceGroupManagers` | LRO: compute.instanceGroupManagers.insert -> done (#27)<br>Created resource |
| 28 | `CREATE` | `GET` `200` | `.../zones/us-central1-a/instanceGroupManagers/`<br>`${instanceGroupManagerID}` | Post-create read (matches `create.yaml`) |
| 29 | `UPDATE` | `PATCH` `200` | `.../zones/us-central1-a/instanceGroupManagers/`<br>`${instanceGroupManagerID}` | LRO: patch -> done (#30)<br>Updated resource (`PATCH`) |
| 31 | `UPDATE` | `GET` `200` | `.../zones/us-central1-a/instanceGroupManagers/`<br>`${instanceGroupManagerID}` | Post-update read (matches `update.yaml`) |
| 32 | `DELETE` | `DELETE` `200` | `.../zones/us-central1-a/instanceGroupManagers/`<br>`${instanceGroupManagerID}` | LRO: compute.instanceGroupManagers.delete -> done (#33)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 2/2 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_zonalcomputeinstancegroupmanager-direct.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
