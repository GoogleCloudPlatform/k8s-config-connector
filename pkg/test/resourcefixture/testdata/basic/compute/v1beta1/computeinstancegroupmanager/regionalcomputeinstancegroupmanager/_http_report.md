# HTTP Lifecycle Report: `regionalcomputeinstancegroupmanager`

- **Primary Resource:** `ComputeInstanceGroupManager` (`compute.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `computeinstancegroupmanager-${uniqueId}`
- **Source Log:** `_http.log` (33 total HTTP entries, 18 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:243570391de964c4`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.instanceLifecyclePolicy.`<br>`.defaultActionOnFailure` | **from:** `"DO_NOTHING"`<br>**to:** `"REPAIR"` | Yes (#21 `PATCH`) | Yes |
| `spec.instanceLifecyclePolicy.`<br>`.forceUpdateOnRepair` | **from:** `"YES"`<br>**to:** `"NO"` | Yes (#21 `PATCH`) | Yes |
| `spec.targetSize` | **from:** `3`<br>**to:** `4` | Yes (#21 `PATCH`) | Yes |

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
| 15 | `CREATE` | `GET` `404` | `.../global/images/debian-12` | Pre-create existence check |
| 16 | `CREATE` | `GET` `200` | `.../global/images/family/debian-12` | Pre-create read |
| 17 | `CREATE` | `GET` `404` | `.../regions/us-central1/instanceGroupManagers/`<br>`${instanceGroupManagerID}` | Pre-create existence check |
| 18 | `CREATE` | `POST` `200` | `.../regions/us-central1/`<br>`instanceGroupManagers` | LRO: compute.instanceGroupManagers.insert -> done (#19)<br>Created resource |
| 20 | `CREATE` | `GET` `200` | `.../regions/us-central1/instanceGroupManagers/`<br>`${instanceGroupManagerID}` | Post-create read (matches `create.yaml`) |
| 21 | `UPDATE` | `PATCH` `200` | `.../regions/us-central1/instanceGroupManagers/`<br>`${instanceGroupManagerID}` | LRO: patch -> done (#22..#24)<br>Updated resource (`PATCH`) |
| 23 | `UPDATE` | `GET` `200` | `.../regions/us-central1/instanceGroupManagers/`<br>`${instanceGroupManagerID}` | Post-update read (matches `update.yaml`) |
| 25 | `DELETE` | `GET` `200` | `.../regions/us-central1/instanceGroupManagers/`<br>`${instanceGroupManagerID}` | Pre-delete read |
| 26 | `DELETE` | `DELETE` `200` | `.../regions/us-central1/instanceGroupManagers/`<br>`${instanceGroupManagerID}` | LRO: compute.instanceGroupManagers.delete -> done (#27)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 3/3 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_regionalcomputeinstancegroupmanager.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
