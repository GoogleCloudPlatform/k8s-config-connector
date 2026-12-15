# HTTP Lifecycle Report: `containercluster-fleet-update`

- **Primary Resource:** `ContainerCluster` (`container.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `containercluster-${uniqueId}`
- **Source Log:** `_http.log` (29 total HTTP entries, 0 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:dfeb612b9e232718`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.fleet.projectRef` | **from:** *(unset)*<br>**to:** `"${projectId}"` | Yes (#17 `PUT`) | Yes |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 1 | `CREATE` | `GET` `404` | `.../locations/us-west2/clusters/`<br>`containercluster-${uniqueId}` | Pre-create existence check |
| 2 | `CREATE` | `POST` `200` | `.../locations/us-west2/clusters` | LRO: create -> done (#3..#29)<br>Created resource |
| 4 | `CREATE` | `GET` `200` | `.../locations/us-west2/clusters/`<br>`containercluster-${uniqueId}` | Post-create read (matches `create.yaml`) |
| 5 | `CREATE` | `GET` `200` | `.../zones/us-west2-c/instanceGroupManagers/`<br>`gke-containercluster-abcdef-normalized-grp` | Post-create read (matches `create.yaml`) |
| 6 | `CREATE` | `GET` `200` | `.../zones/us-west2-b/instanceGroupManagers/`<br>`gke-containercluster-abcdef-normalized-grp` | Post-create read (matches `create.yaml`) |
| 7 | `CREATE` | `GET` `200` | `.../zones/us-west2-a/instanceGroupManagers/`<br>`gke-containercluster-abcdef-normalized-grp` | Post-create read (matches `create.yaml`) |
| 8 | `CREATE` | `GET` `200` | `.../locations/us-west2/clusters/`<br>`containercluster-${uniqueId}` | Post-create read (matches `create.yaml`) |
| 9 | `CREATE` | `GET` `200` | `.../zones/us-west2-c/instanceGroupManagers/`<br>`gke-containercluster-abcdef-normalized-grp` | Post-create read (matches `create.yaml`) |
| 10 | `CREATE` | `GET` `200` | `.../zones/us-west2-b/instanceGroupManagers/`<br>`gke-containercluster-abcdef-normalized-grp` | Post-create read (matches `create.yaml`) |
| 11 | `CREATE` | `GET` `200` | `.../zones/us-west2-a/instanceGroupManagers/`<br>`gke-containercluster-abcdef-normalized-grp` | Post-create read (matches `create.yaml`) |
| 12 | `UPDATE` | `GET` `200` | `.../locations/us-west2/clusters/`<br>`containercluster-${uniqueId}` | Pre-update read |
| 13 | `UPDATE` | `GET` `200` | `.../zones/us-west2-c/instanceGroupManagers/`<br>`gke-containercluster-abcdef-normalized-grp` | Pre-update read |
| 14 | `UPDATE` | `GET` `200` | `.../zones/us-west2-b/instanceGroupManagers/`<br>`gke-containercluster-abcdef-normalized-grp` | Pre-update read |
| 15 | `UPDATE` | `GET` `200` | `.../zones/us-west2-a/instanceGroupManagers/`<br>`gke-containercluster-abcdef-normalized-grp` | Pre-update read |
| 16 | `UPDATE` | `GET` `200` | `.../locations/us-west2/clusters/`<br>`containercluster-${uniqueId}` | Pre-update read |
| 17 | `UPDATE` | `PUT` `200` | `.../locations/us-west2/clusters/`<br>`containercluster-${uniqueId}` | Updated resource (`PUT`) |
| 19 | `UPDATE` | `GET` `200` | `.../locations/us-west2/clusters/`<br>`containercluster-${uniqueId}` | Post-update read (matches `update.yaml`) |
| 20 | `UPDATE` | `GET` `200` | `.../zones/us-west2-c/instanceGroupManagers/`<br>`gke-containercluster-abcdef-normalized-grp` | Post-update read (matches `update.yaml`) |
| 21 | `UPDATE` | `GET` `200` | `.../zones/us-west2-b/instanceGroupManagers/`<br>`gke-containercluster-abcdef-normalized-grp` | Post-update read (matches `update.yaml`) |
| 22 | `UPDATE` | `GET` `200` | `.../zones/us-west2-a/instanceGroupManagers/`<br>`gke-containercluster-abcdef-normalized-grp` | Post-update read (matches `update.yaml`) |
| 23 | `DELETE` | `GET` `200` | `.../locations/us-west2/clusters/`<br>`containercluster-${uniqueId}` | Pre-delete read |
| 24 | `DELETE` | `GET` `200` | `.../zones/us-west2-c/instanceGroupManagers/`<br>`gke-containercluster-abcdef-normalized-grp` | Pre-delete read |
| 25 | `DELETE` | `GET` `200` | `.../zones/us-west2-b/instanceGroupManagers/`<br>`gke-containercluster-abcdef-normalized-grp` | Pre-delete read |
| 26 | `DELETE` | `GET` `200` | `.../zones/us-west2-a/instanceGroupManagers/`<br>`gke-containercluster-abcdef-normalized-grp` | Pre-delete read |
| 27 | `DELETE` | `GET` `200` | `.../locations/us-west2/clusters/`<br>`containercluster-${uniqueId}` | Pre-delete read |
| 28 | `DELETE` | `DELETE` `200` | `.../locations/us-west2/clusters/`<br>`containercluster-${uniqueId}` | Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 1/1 mutated fields from `update.yaml` sent in `UPDATE` phase (`PUT`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_containercluster-fleet-update.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
