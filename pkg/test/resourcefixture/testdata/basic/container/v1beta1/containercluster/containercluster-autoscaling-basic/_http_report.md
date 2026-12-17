# HTTP Lifecycle Report: `containercluster-autoscaling-basic`

- **Primary Resource:** `ContainerCluster` (`container.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `containercluster-${uniqueId}`
- **Source Log:** `_http.log` (26 total HTTP entries, 0 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:ac82cbb0b79609c2`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.clusterAutoscaling.`<br>`.autoProvisioningDefaults.`<br>`.diskType` | **from:** `"pd-standard"`<br>**to:** `"pd-ssd"` | Yes (#16 `PUT`) | Yes |
| `spec.clusterAutoscaling.`<br>`.autoProvisioningDefaults.`<br>`.management.autoRepair` | **from:** `false`<br>**to:** `true` | Yes (#16 `PUT`) | Yes |
| `spec.clusterAutoscaling.`<br>`.autoProvisioningDefaults.`<br>`.oauthScopes` | **from:** `["https://www.googleapis.com/auth/devstorage.read_only", "htt...`<br>**to:** `["https://www.googleapis.com/auth/logging.write", "https://ww...` | Yes (#16 `PUT`) | Yes |
| `spec.clusterAutoscaling.`<br>`.resourceLimits` | **from:** `[{"maximum": 1, "resourceType": "cpu"}, {"maximum": 1024, "re...`<br>**to:** `[{"maximum": 2, "resourceType": "cpu"}, {"maximum": 2048, "re...` | Yes (#16 `PUT`) | Yes |
| `spec.nodePoolAutoConfig.`<br>`.networkTags.tags` | **from:** `["test-autoscaling"]`<br>**to:** `["test-autoscaling-updated"]` | Yes (#18 `PUT`) | Yes |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 1 | `CREATE` | `GET` `404` | `.../locations/us-central1-a/clusters/`<br>`containercluster-${uniqueId}` | Pre-create existence check |
| 2 | `CREATE` | `POST` `200` | `.../locations/us-central1-a/clusters` | LRO: create -> done (#3..#26)<br>Created resource |
| 4 | `CREATE` | `GET` `200` | `.../locations/us-central1-a/clusters/`<br>`containercluster-${uniqueId}` | Post-create read (matches `create.yaml`) |
| 5 | `CREATE` | `GET` `200` | `.../zones/us-central1-a/instanceGroupManagers/`<br>`gke-containercluster-abcdef-normalized-grp` | Post-create read (matches `create.yaml`) |
| 6 | `CREATE` | `GET` `200` | `.../locations/us-central1-a/clusters/`<br>`containercluster-${uniqueId}` | Post-create read (matches `create.yaml`) |
| 7 | `CREATE` | `GET` `200` | `.../zones/us-central1-a/instanceGroupManagers/`<br>`gke-containercluster-abcdef-normalized-grp` | Post-create read (matches `create.yaml`) |
| 8 | `CREATE` | `GET` `200` | `.../locations/us-central1-a/clusters/`<br>`containercluster-${uniqueId}` | Post-create read (matches `create.yaml`) |
| 9 | `CREATE` | `PUT` `200` | `.../locations/us-central1-a/clusters/`<br>`containercluster-${uniqueId}` | Composite create follow-up (`PUT`) |
| 11 | `CREATE` | `GET` `200` | `.../locations/us-central1-a/clusters/`<br>`containercluster-${uniqueId}` | Post-create read (matches `create.yaml`) |
| 12 | `CREATE` | `GET` `200` | `.../zones/us-central1-a/instanceGroupManagers/`<br>`gke-containercluster-abcdef-normalized-grp` | Post-create read (matches `create.yaml`) |
| 13 | `UPDATE` | `GET` `200` | `.../locations/us-central1-a/clusters/`<br>`containercluster-${uniqueId}` | Pre-update read |
| 14 | `UPDATE` | `GET` `200` | `.../zones/us-central1-a/instanceGroupManagers/`<br>`gke-containercluster-abcdef-normalized-grp` | Pre-update read |
| 15 | `UPDATE` | `GET` `200` | `.../locations/us-central1-a/clusters/`<br>`containercluster-${uniqueId}` | Pre-update read |
| 16 | `UPDATE` | `PUT` `200` | `.../locations/us-central1-a/clusters/`<br>`containercluster-${uniqueId}` | Updated resource (`PUT`) |
| 18 | `UPDATE` | `PUT` `200` | `.../locations/us-central1-a/clusters/`<br>`containercluster-${uniqueId}` | Updated resource (`PUT`) |
| 20 | `UPDATE` | `GET` `200` | `.../locations/us-central1-a/clusters/`<br>`containercluster-${uniqueId}` | Post-update read (matches `update.yaml`) |
| 21 | `UPDATE` | `GET` `200` | `.../zones/us-central1-a/instanceGroupManagers/`<br>`gke-containercluster-abcdef-normalized-grp` | Post-update read (matches `update.yaml`) |
| 22 | `DELETE` | `GET` `200` | `.../locations/us-central1-a/clusters/`<br>`containercluster-${uniqueId}` | Pre-delete read |
| 23 | `DELETE` | `GET` `200` | `.../zones/us-central1-a/instanceGroupManagers/`<br>`gke-containercluster-abcdef-normalized-grp` | Pre-delete read |
| 24 | `DELETE` | `GET` `200` | `.../locations/us-central1-a/clusters/`<br>`containercluster-${uniqueId}` | Pre-delete read |
| 25 | `DELETE` | `DELETE` `200` | `.../locations/us-central1-a/clusters/`<br>`containercluster-${uniqueId}` | Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created via composite create (2 mutation RPCs) and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 5/5 mutated fields from `update.yaml` sent across 2 `UPDATE` mutation RPCs.
- [x] **V3 (End-State):** Final GCP response and `_generated_object_containercluster-autoscaling-basic.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
