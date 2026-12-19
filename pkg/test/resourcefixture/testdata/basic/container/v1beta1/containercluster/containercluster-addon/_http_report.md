# HTTP Lifecycle Report: `containercluster-addon`

- **Primary Resource:** `ContainerCluster` (`container.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `containercluster-${uniqueId}`
- **Source Log:** `_http.log` (19 total HTTP entries, 0 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:e6e12c46f89e2541`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.addonsConfig.cloudrunConfig.`<br>`.loadBalancerType` | **from:** *(unset)*<br>**to:** `"LOAD_BALANCER_TYPE_INTERNAL"` | Yes (#11 `PUT`) | Yes |
| `spec.addonsConfig.`<br>`.configConnectorConfig.enabled` | **from:** `false`<br>**to:** `true` | Yes (#11 `PUT`) | Yes |
| `spec.addonsConfig.dnsCacheConfig.`<br>`.enabled` | **from:** `false`<br>**to:** `true` | Yes (#11 `PUT`) | Yes |
| `spec.addonsConfig.`<br>`.gcePersistentDiskCsiDriverConfig.`<br>`.enabled` | **from:** `false`<br>**to:** `true` | Yes (#11 `PUT`) | Yes |
| `spec.addonsConfig.`<br>`.gcpFilestoreCsiDriverConfig.`<br>`.enabled` | **from:** `false`<br>**to:** `true` | Yes (#11 `PUT`) | Yes |
| `spec.addonsConfig.`<br>`.gcsFuseCsiDriverConfig.enabled` | **from:** `false`<br>**to:** `true` | Yes (#11 `PUT`) | Yes |
| `spec.addonsConfig.`<br>`.gkeBackupAgentConfig.enabled` | **from:** `false`<br>**to:** `true` | Yes (#11 `PUT`) | Yes |
| `spec.addonsConfig.`<br>`.horizontalPodAutoscaling.`<br>`.disabled` | **from:** `true`<br>**to:** `false` | Yes (#11 `PUT`) | Yes |
| `spec.addonsConfig.`<br>`.httpLoadBalancing.disabled` | **from:** `true`<br>**to:** `false` | Yes (#11 `PUT`) | Yes |
| `spec.addonsConfig.istioConfig.`<br>`.auth` | **from:** `"AUTH_MUTUAL_TLS"`<br>**to:** `"AUTH_NONE"` | Yes (#11 `PUT`) | Yes |
| `spec.addonsConfig.istioConfig.`<br>`.disabled` | **from:** `true`<br>**to:** `false` | Yes (#11 `PUT`) | Yes |
| `spec.addonsConfig.kalmConfig.`<br>`.enabled` | **from:** `false`<br>**to:** `true` | Yes (#11 `PUT`) | Yes |
| `spec.addonsConfig.`<br>`.lustreCsiDriverConfig.`<br>`.enableLegacyLustrePort` | **from:** `false`<br>**to:** `true` | Yes (#11 `PUT`) | Yes |
| `spec.addonsConfig.`<br>`.lustreCsiDriverConfig.enabled` | **from:** `false`<br>**to:** `true` | Yes (#11 `PUT`) | Yes |
| `spec.addonsConfig.`<br>`.networkPolicyConfig.disabled` | **from:** `true`<br>**to:** `false` | Yes (#11 `PUT`) | Yes |
| `spec.addonsConfig.`<br>`.parallelstoreCsiDriverConfig.`<br>`.enabled` | **from:** `false`<br>**to:** `true` | Yes (#11 `PUT`) | Yes |
| `spec.addonsConfig.`<br>`.rayOperatorConfig.enabled` | **from:** `false`<br>**to:** `true` | Yes (#11 `PUT`) | Yes |
| `spec.addonsConfig.`<br>`.rayOperatorConfig.`<br>`.rayClusterLoggingConfig.enabled` | **from:** *(unset)*<br>**to:** `true` | Yes (#11 `PUT`) | Yes |
| `spec.addonsConfig.`<br>`.rayOperatorConfig.`<br>`.rayClusterMonitoringConfig.`<br>`.enabled` | **from:** *(unset)*<br>**to:** `true` | Yes (#11 `PUT`) | Yes |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 1 | `CREATE` | `GET` `404` | `.../locations/us-central1-a/clusters/`<br>`containercluster-${uniqueId}` | Pre-create existence check |
| 2 | `CREATE` | `POST` `200` | `.../locations/us-central1-a/clusters` | LRO: create -> done (#3..#19)<br>Created resource |
| 4 | `CREATE` | `GET` `200` | `.../locations/us-central1-a/clusters/`<br>`containercluster-${uniqueId}` | Post-create read (matches `create.yaml`) |
| 5 | `CREATE` | `GET` `200` | `.../zones/us-central1-a/instanceGroupManagers/`<br>`gke-containercluster-abcdef-normalized-grp` | Post-create read (matches `create.yaml`) |
| 6 | `CREATE` | `GET` `200` | `.../locations/us-central1-a/clusters/`<br>`containercluster-${uniqueId}` | Post-create read (matches `create.yaml`) |
| 7 | `CREATE` | `GET` `200` | `.../zones/us-central1-a/instanceGroupManagers/`<br>`gke-containercluster-abcdef-normalized-grp` | Post-create read (matches `create.yaml`) |
| 8 | `UPDATE` | `GET` `200` | `.../locations/us-central1-a/clusters/`<br>`containercluster-${uniqueId}` | Pre-update read |
| 9 | `UPDATE` | `GET` `200` | `.../zones/us-central1-a/instanceGroupManagers/`<br>`gke-containercluster-abcdef-normalized-grp` | Pre-update read |
| 10 | `UPDATE` | `GET` `200` | `.../locations/us-central1-a/clusters/`<br>`containercluster-${uniqueId}` | Pre-update read |
| 11 | `UPDATE` | `PUT` `200` | `.../locations/us-central1-a/clusters/`<br>`containercluster-${uniqueId}` | Updated resource (`PUT`) |
| 13 | `UPDATE` | `GET` `200` | `.../locations/us-central1-a/clusters/`<br>`containercluster-${uniqueId}` | Post-update read (matches `update.yaml`) |
| 14 | `UPDATE` | `GET` `200` | `.../zones/us-central1-a/instanceGroupManagers/`<br>`gke-containercluster-abcdef-normalized-grp` | Post-update read (matches `update.yaml`) |
| 15 | `DELETE` | `GET` `200` | `.../locations/us-central1-a/clusters/`<br>`containercluster-${uniqueId}` | Pre-delete read |
| 16 | `DELETE` | `GET` `200` | `.../zones/us-central1-a/instanceGroupManagers/`<br>`gke-containercluster-abcdef-normalized-grp` | Pre-delete read |
| 17 | `DELETE` | `GET` `200` | `.../locations/us-central1-a/clusters/`<br>`containercluster-${uniqueId}` | Pre-delete read |
| 18 | `DELETE` | `DELETE` `200` | `.../locations/us-central1-a/clusters/`<br>`containercluster-${uniqueId}` | Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 19/19 mutated fields from `update.yaml` sent in `UPDATE` phase (`PUT`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_containercluster-addon.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
