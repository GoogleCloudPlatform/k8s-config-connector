# HTTP Lifecycle Report: `containernodepool-maintenancepolicy`

- **Primary Resource:** `ContainerNodePool` (`container.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `nodepool-sample-${uniqueId}`
- **Source Log:** `_http.log` (18 total HTTP entries, 9 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:0d579d51d4caea19`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.maintenancePolicy.`<br>`.exclusionUntilEndOfSupport.`<br>`.enabled` | **from:** `true`<br>**to:** `false` | Yes (#11 `PUT`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `ContainerCluster` | 9 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 5 | `CREATE` | `GET` `200` | `.../zones/us-central1-a/instanceGroupManagers/`<br>`gke-containercluster-abcdef-normalized-grp` | Pre-create read |
| 7 | `CREATE` | `GET` `200` | `.../zones/us-central1-a/instanceGroupManagers/`<br>`gke-containercluster-abcdef-normalized-grp` | Pre-create read |
| 8 | `CREATE` | `GET` `404` | `.../locations/us-central1-a/clusters/cluster-sample-${uniqueId}/nodePools/`<br>`nodepool-sample-${uniqueId}` | Pre-create existence check |
| 9 | `CREATE` | `POST` `200` | `.../locations/us-central1-a/clusters/cluster-sample-${uniqueId}/`<br>`nodePools` | Created resource |
| 10 | `CREATE` | `GET` `200` | `.../locations/us-central1-a/clusters/cluster-sample-${uniqueId}/nodePools/`<br>`nodepool-sample-${uniqueId}` | Post-create read (matches `create.yaml`) |
| 11 | `UPDATE` | `PUT` `200` | `.../locations/us-central1-a/clusters/cluster-sample-${uniqueId}/nodePools/`<br>`nodepool-sample-${uniqueId}` | Updated resource (`PUT`) |
| 12 | `UPDATE` | `GET` `200` | `.../locations/us-central1-a/clusters/cluster-sample-${uniqueId}/nodePools/`<br>`nodepool-sample-${uniqueId}` | Post-update read (matches `update.yaml`) |
| 13 | `DELETE` | `DELETE` `200` | `.../locations/us-central1-a/clusters/cluster-sample-${uniqueId}/nodePools/`<br>`nodepool-sample-${uniqueId}` | Deleted resource |
| 15 | `DELETE` | `GET` `200` | `.../zones/us-central1-a/instanceGroupManagers/`<br>`gke-containercluster-abcdef-normalized-grp` | Pre-delete read |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 1/1 mutated fields from `update.yaml` sent in `UPDATE` phase (`PUT`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_containernodepool-maintenancepolicy.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
