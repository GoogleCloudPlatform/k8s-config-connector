# HTTP Lifecycle Report: `fullrediscluster`

- **Primary Resource:** `RedisCluster` (`redis.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `rediscluster-${uniqueId}`
- **Source Log:** `_http.log` (61 total HTTP entries, 42 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:d4d144297bedd249`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.automatedBackupConfig.`<br>`.fixedFrequencySchedule.`<br>`.startTime.hours` | **from:** `14`<br>**to:** `15` | Yes (#29 `PATCH`, #31 `PATCH`, #34 `PATCH`, #36 `PATCH`, #38 `PATCH`, #40 `PATCH`) | Yes |
| `spec.automatedBackupConfig.`<br>`.retention` | **from:** `"2592000s"`<br>**to:** `"1209600s"` | Yes (#29 `PATCH`, #31 `PATCH`, #34 `PATCH`, #36 `PATCH`, #38 `PATCH`, #40 `PATCH`) | Yes |
| `spec.deletionProtectionEnabled` | **from:** `true`<br>**to:** `false` | Yes (#29 `PATCH`, #31 `PATCH`, #34 `PATCH`, #36 `PATCH`, #38 `PATCH`, #40 `PATCH`) | Yes |
| `spec.maintenancePolicy.`<br>`.weeklyMaintenanceWindow` | **from:** `[{"day": "SUNDAY", "startTime": {"hours": 2, "minutes": 0, "n...`<br>**to:** `[{"day": "MONDAY", "startTime": {"hours": 3, "minutes": 0, "n...` | Yes (#29 `PATCH`, #31 `PATCH`, #34 `PATCH`, #36 `PATCH`, #38 `PATCH`, #40 `PATCH`) | Yes |
| `spec.persistenceConfig.mode` | **from:** `"AOF"`<br>**to:** `"RDB"` | Yes (#29 `PATCH`, #31 `PATCH`, #34 `PATCH`, #36 `PATCH`, #38 `PATCH`, #40 `PATCH`) | Yes |
| `spec.persistenceConfig.rdbConfig.`<br>`.rdbSnapshotPeriod` | **from:** *(unset)*<br>**to:** `"ONE_HOUR"` | Yes (#29 `PATCH`, #31 `PATCH`, #34 `PATCH`, #36 `PATCH`, #38 `PATCH`, #40 `PATCH`) | Yes |
| `spec.persistenceConfig.rdbConfig.`<br>`.rdbSnapshotStartTime` | **from:** *(unset)*<br>**to:** `"2024-10-02T15:01:23Z"` | Yes (#29 `PATCH`, #31 `PATCH`, #34 `PATCH`, #36 `PATCH`, #38 `PATCH`, #40 `PATCH`) | Yes |
| `spec.redisConfigs.maxclients` | **from:** *(unset)*<br>**to:** `"10"` | Yes (#29 `PATCH`, #31 `PATCH`, #34 `PATCH`, #36 `PATCH`, #38 `PATCH`, #40 `PATCH`) | Yes |
| `spec.replicaCount` | **from:** `2`<br>**to:** `1` | Yes (#29 `PATCH`, #31 `PATCH`, #34 `PATCH`, #36 `PATCH`, #38 `PATCH`, #40 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `ComputeNetwork` | 9 | `CREATE`, `DELETE` |
| `ComputeSubnetwork` | 5 | `CREATE`, `DELETE` |
| `KMSCryptoKey` | 13 | `CREATE`, `UPDATE`, `DELETE` |
| `KMSKeyRing` | 5 | `CREATE`, `DELETE` |
| `NetworkConnectivityServiceConnectionPolicy` | 10 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 25 | `CREATE` | `GET` `404` | `.../locations/us-central1/clusters/`<br>`rediscluster-${uniqueId}` | Pre-create existence check |
| 26 | `CREATE` | `POST` `200` | `.../locations/us-central1/clusters`<br>`?clusterId=rediscluster-${uniqueId}` | LRO: create -> done (#27)<br>Created resource |
| 28 | `UPDATE` | `GET` `200` | `.../locations/us-central1/clusters/`<br>`rediscluster-${uniqueId}` | Pre-update read |
| 29 | `UPDATE` | `PATCH` `200` | `.../locations/us-central1/clusters/`<br>`rediscluster-${uniqueId}` | LRO: update -> done (#30)<br>updateMask: automatedBackupConfig |
| 31 | `UPDATE` | `PATCH` `200` | `.../locations/us-central1/clusters/`<br>`rediscluster-${uniqueId}` | LRO: update -> done (#33)<br>updateMask: deletionProtectionEnabled |
| 34 | `UPDATE` | `PATCH` `200` | `.../locations/us-central1/clusters/`<br>`rediscluster-${uniqueId}` | LRO: update -> done (#35)<br>updateMask: maintenancePolicy |
| 36 | `UPDATE` | `PATCH` `200` | `.../locations/us-central1/clusters/`<br>`rediscluster-${uniqueId}` | LRO: update -> done (#37)<br>updateMask: persistenceConfig |
| 38 | `UPDATE` | `PATCH` `200` | `.../locations/us-central1/clusters/`<br>`rediscluster-${uniqueId}` | LRO: update -> done (#39)<br>updateMask: redisConfigs |
| 40 | `UPDATE` | `PATCH` `200` | `.../locations/us-central1/clusters/`<br>`rediscluster-${uniqueId}` | LRO: update -> done (#41)<br>updateMask: replicaCount |
| 42 | `DELETE` | `GET` `200` | `.../locations/us-central1/clusters/`<br>`rediscluster-${uniqueId}` | Pre-delete read |
| 43 | `DELETE` | `DELETE` `200` | `.../locations/us-central1/clusters/`<br>`rediscluster-${uniqueId}` | LRO: delete -> done (#46)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 9/9 mutated fields from `update.yaml` sent across 6 `UPDATE` mutation RPCs.
- [x] **V3 (End-State):** Final GCP response and `_generated_object_fullrediscluster.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
