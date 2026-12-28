# HTTP Lifecycle Report: `containernodepool-kubeletconfig`

- **Primary Resource:** `ContainerNodePool` (`container.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `nodepool-sample-${uniqueId}`
- **Source Log:** `_http.log` (18 total HTTP entries, 9 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:bd1eb3562858f9d9`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.nodeConfig.kubeletConfig.`<br>`.allowedUnsafeSysctls` | **from:** `["kernel.msg*", "net.core.somaxconn"]`<br>**to:** `["kernel.msg*", "kernel.sem", "net.core.somaxconn"]` | Yes (#11 `PUT`) | Yes |
| `spec.nodeConfig.kubeletConfig.`<br>`.imageGcHighThresholdPercent` | **from:** `70`<br>**to:** `80` | Yes (#11 `PUT`) | Yes |
| `spec.nodeConfig.kubeletConfig.`<br>`.imageGcLowThresholdPercent` | **from:** `50`<br>**to:** `60` | Yes (#11 `PUT`) | Yes |
| `spec.nodeConfig.kubeletConfig.`<br>`.imageMaximumGcAge` | **from:** `"1h0m0s"`<br>**to:** `"2h0m0s"` | Yes (#11 `PUT`) | Yes |
| `spec.nodeConfig.kubeletConfig.`<br>`.imageMinimumGcAge` | **from:** `"1m0s"`<br>**to:** `"2m0s"` | Yes (#11 `PUT`) | Yes |
| `spec.nodeConfig.kubeletConfig.`<br>`.insecureKubeletReadonlyPortEnabled` | **from:** `false`<br>**to:** `true` | Yes (#11 `PUT`) | Yes |
| `spec.nodeConfig.kubeletConfig.`<br>`.podPidsLimit` | **from:** `1024`<br>**to:** `2048` | Yes (#11 `PUT`) | Yes |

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
- [x] **V2 (Update):** 7/7 mutated fields from `update.yaml` sent in `UPDATE` phase (`PUT`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_containernodepool-kubeletconfig.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
