# HTTP Lifecycle Report: `containercluster-dataplanev2`

- **Primary Resource:** `ContainerCluster` (`container.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `cluster-sample-${uniqueId}`
- **Source Log:** `_http.log` (80 total HTTP entries, 63 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:4efe6328d891efdd`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.`<br>`.enableCiliumClusterwideNetworkPolicy` | **from:** `true`<br>**to:** `false` | Yes (#19 `PUT`, #21 `POST`) | Yes |
| `metadata.labels.label-one` | **from:** `"value-one"`<br>**to:** `"value-two"` | Yes (#21 `POST`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `ComputeNetwork` | 39 | `CREATE`, `UPDATE`, `DELETE` |
| `ComputeSubnetwork` | 24 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 9 | `CREATE` | `GET` `404` | `.../locations/us-central1-a/clusters/`<br>`cluster-sample-${uniqueId}` | Pre-create existence check |
| 10 | `CREATE` | `POST` `200` | `.../locations/us-central1-a/clusters` | Created resource |
| 12 | `CREATE` | `GET` `200` | `.../locations/us-central1-a/clusters/`<br>`cluster-sample-${uniqueId}` | Post-create read (matches `create.yaml`) |
| 13 | `CREATE` | `GET` `200` | `.../zones/us-central1-a/instanceGroupManagers/`<br>`gke-containercluster-abcdef-normalized-grp` | Post-create read (matches `create.yaml`) |
| 14 | `CREATE` | `GET` `200` | `.../locations/us-central1-a/clusters/`<br>`cluster-sample-${uniqueId}` | Post-create read (matches `create.yaml`) |
| 15 | `CREATE` | `GET` `200` | `.../zones/us-central1-a/instanceGroupManagers/`<br>`gke-containercluster-abcdef-normalized-grp` | Post-create read (matches `create.yaml`) |
| 16 | `UPDATE` | `GET` `200` | `.../locations/us-central1-a/clusters/`<br>`cluster-sample-${uniqueId}` | Pre-update read |
| 17 | `UPDATE` | `GET` `200` | `.../zones/us-central1-a/instanceGroupManagers/`<br>`gke-containercluster-abcdef-normalized-grp` | Pre-update read |
| 18 | `UPDATE` | `GET` `200` | `.../locations/us-central1-a/clusters/`<br>`cluster-sample-${uniqueId}` | Pre-update read |
| 19 | `UPDATE` | `PUT` `200` | `.../locations/us-central1-a/clusters/`<br>`cluster-sample-${uniqueId}` | Updated resource (`PUT`) |
| 21 | `UPDATE` | `POST` `200` | `.../locations/us-central1-a/clusters/`<br>`cluster-sample-${uniqueId}:setResourceLabels` | Updated resource (`POST`) |
| 23 | `UPDATE` | `GET` `200` | `.../locations/us-central1-a/clusters/`<br>`cluster-sample-${uniqueId}` | Post-update read (matches `update.yaml`) |
| 24 | `UPDATE` | `GET` `200` | `.../zones/us-central1-a/instanceGroupManagers/`<br>`gke-containercluster-abcdef-normalized-grp` | Post-update read (matches `update.yaml`) |
| 26 | `DELETE` | `GET` `200` | `.../locations/us-central1-a/clusters/`<br>`cluster-sample-${uniqueId}` | Pre-delete read |
| 28 | `DELETE` | `GET` `200` | `.../zones/us-central1-a/instanceGroupManagers/`<br>`gke-containercluster-abcdef-normalized-grp` | Pre-delete read |
| 29 | `DELETE` | `GET` `200` | `.../locations/us-central1-a/clusters/`<br>`cluster-sample-${uniqueId}` | Pre-delete read |
| 34 | `DELETE` | `DELETE` `200` | `.../locations/us-central1-a/clusters/`<br>`cluster-sample-${uniqueId}` | Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 2/2 mutated fields from `update.yaml` sent across 2 `UPDATE` mutation RPCs.
- [x] **V3 (End-State):** Final GCP response and `_generated_object_containercluster-dataplanev2.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
