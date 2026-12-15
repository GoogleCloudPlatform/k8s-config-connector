# HTTP Lifecycle Report: `dataprocnodegroup-minimal`

- **Primary Resource:** `DataprocNodeGroup` (`dataproc.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `dataprocnodegroup-${uniqueId} (resourceID: driver-pool)`
- **Source Log:** `_http.log` (26 total HTTP entries, 22 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:0efa0b426702dd5d`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.nodeGroupConfig.`<br>`.numInstances` | **from:** *(unset)*<br>**to:** `2` | Yes (#14 `POST`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `DataprocCluster` | 7 | `CREATE`, `DELETE` |
| `IAMPolicy` | 15 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 13 | `CREATE` | `GET` `200` | `.../regions/us-central1/clusters/dataproccluster-${uniqueId}/nodeGroups/`<br>`driver-pool` | Pre-create read |
| 14 | `UPDATE` | `POST` `200` | `.../regions/us-central1/clusters/dataproccluster-${uniqueId}/nodeGroups/`<br>`driver-pool:resize` | LRO: create -> done (#15)<br>Updated resource (`POST`) |
| 16 | `UPDATE` | `GET` `200` | `.../regions/us-central1/clusters/dataproccluster-${uniqueId}/nodeGroups/`<br>`driver-pool` | Post-update read (matches `update.yaml`) |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource acquired via existing state (`GET 200 OK` in `CREATE` phase).
- [x] **V2 (Update):** 1/1 mutated fields from `update.yaml` sent in `UPDATE` phase (`POST`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_dataprocnodegroup-minimal.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** No `DELETE` RPC required (resource is non-deletable or configured with abandon deletion policy).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
