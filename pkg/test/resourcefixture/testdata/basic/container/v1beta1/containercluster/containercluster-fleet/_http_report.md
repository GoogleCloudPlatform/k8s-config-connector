# HTTP Lifecycle Report: `containercluster-fleet`

- **Primary Resource:** `ContainerCluster` (`container.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `containercluster-${uniqueId}`
- **Source Log:** `_http.log` (18 total HTTP entries, 0 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:9e92654ba0e1ef4d`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

_No `update.yaml` in this fixture._

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 1 | `CREATE` | `GET` `404` | `.../locations/us-west2/clusters/`<br>`containercluster-${uniqueId}` | Pre-create existence check |
| 2 | `CREATE` | `POST` `200` | `.../locations/us-west2/clusters` | LRO: create -> done (#3..#18)<br>Created resource |
| 4 | `CREATE` | `GET` `200` | `.../locations/us-west2/clusters/`<br>`containercluster-${uniqueId}` | Post-create read (matches `create.yaml`) |
| 5 | `CREATE` | `GET` `200` | `.../zones/us-west2-a/instanceGroupManagers/`<br>`gke-containercluster-abcdef-normalized-grp` | Post-create read (matches `create.yaml`) |
| 6 | `CREATE` | `GET` `200` | `.../zones/us-west2-b/instanceGroupManagers/`<br>`gke-containercluster-abcdef-normalized-grp` | Post-create read (matches `create.yaml`) |
| 7 | `CREATE` | `GET` `200` | `.../zones/us-west2-c/instanceGroupManagers/`<br>`gke-containercluster-abcdef-normalized-grp` | Post-create read (matches `create.yaml`) |
| 8 | `CREATE` | `GET` `200` | `.../locations/us-west2/clusters/`<br>`containercluster-${uniqueId}` | Post-create read (matches `create.yaml`) |
| 9 | `CREATE` | `GET` `200` | `.../zones/us-west2-a/instanceGroupManagers/`<br>`gke-containercluster-abcdef-normalized-grp` | Post-create read (matches `create.yaml`) |
| 10 | `CREATE` | `GET` `200` | `.../zones/us-west2-b/instanceGroupManagers/`<br>`gke-containercluster-abcdef-normalized-grp` | Post-create read (matches `create.yaml`) |
| 11 | `CREATE` | `GET` `200` | `.../zones/us-west2-c/instanceGroupManagers/`<br>`gke-containercluster-abcdef-normalized-grp` | Post-create read (matches `create.yaml`) |
| 12 | `DELETE` | `GET` `200` | `.../locations/us-west2/clusters/`<br>`containercluster-${uniqueId}` | Pre-delete read |
| 13 | `DELETE` | `GET` `200` | `.../zones/us-west2-a/instanceGroupManagers/`<br>`gke-containercluster-abcdef-normalized-grp` | Pre-delete read |
| 14 | `DELETE` | `GET` `200` | `.../zones/us-west2-b/instanceGroupManagers/`<br>`gke-containercluster-abcdef-normalized-grp` | Pre-delete read |
| 15 | `DELETE` | `GET` `200` | `.../zones/us-west2-c/instanceGroupManagers/`<br>`gke-containercluster-abcdef-normalized-grp` | Pre-delete read |
| 16 | `DELETE` | `GET` `200` | `.../locations/us-west2/clusters/`<br>`containercluster-${uniqueId}` | Pre-delete read |
| 17 | `DELETE` | `DELETE` `200` | `.../locations/us-west2/clusters/`<br>`containercluster-${uniqueId}` | Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** N/A (no `update.yaml` in fixture).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_containercluster-fleet.golden.yaml` match `create.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
