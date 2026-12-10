# HTTP Lifecycle Report: `composerenvironmentdefaultsandupdaters`

- **Primary Resource:** `ComposerEnvironment` (`composer.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `composerenvironment-${uniqueId}`
- **Source Log:** `_http.log` (35 total HTTP entries, 14 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:6b24c47eebf693bc`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.config.dataRetentionConfig.`<br>`.airflowMetadataRetentionConfig.`<br>`.retentionDays` | **from:** `60`<br>**to:** `30` | Yes (#19 `PATCH`, #21 `PATCH`) | Yes |
| `spec.config.maintenanceWindow.`<br>`.recurrence` | **from:** `"FREQ=WEEKLY;BYDAY=SA,SU"`<br>**to:** `"FREQ=WEEKLY;BYDAY=FR,SA,SU"` | Yes (#19 `PATCH`, #21 `PATCH`, #23 `PATCH`) | Yes |
| `spec.config.nodeConfig.`<br>`.networkRef` | **from:** *(unset)*<br>**to:** `"projects/${projectId}/global/networks/default"` | Yes (#29 `PATCH`) | Yes |
| `spec.config.nodeConfig.`<br>`.serviceAccountRef` | **from:** `"sa-${uniqueId}"`<br>**to:** *(unset)* | Yes (#17 `PATCH`, #19 `PATCH`, #21 `PATCH`, #23 `PATCH`, #25 `PATCH`, #27 `PATCH`, #29 `PATCH`) | Yes |
| `spec.config.nodeConfig.`<br>`.subnetworkRef` | **from:** *(unset)*<br>**to:** `"projects/${projectId}/regions/us-central1/subnetworks/default"` | Yes (#29 `PATCH`) | Yes |
| `spec.config.`<br>`.privateEnvironmentConfig.`<br>`.enablePrivateBuildsOnly` | **from:** `true`<br>**to:** `false` | Yes (#17 `PATCH`, #19 `PATCH`, #21 `PATCH`, #23 `PATCH`, #25 `PATCH`, #27 `PATCH`, #29 `PATCH`) | Yes |
| `spec.config.`<br>`.privateEnvironmentConfig.`<br>`.enablePrivateEnvironment` | **from:** *(unset)*<br>**to:** `true` | Yes (#27 `PATCH`) | Yes |
| `spec.config.softwareConfig.`<br>`.cloudDataLineageIntegration.`<br>`.enabled` | **from:** `true`<br>**to:** `false` | Yes (#17 `PATCH`, #19 `PATCH`, #21 `PATCH`, #23 `PATCH`, #25 `PATCH`, #27 `PATCH`, #29 `PATCH`) | Yes |
| `spec.config.softwareConfig.`<br>`.webServerPluginsMode` | **from:** *(unset)*<br>**to:** `"PLUGINS_DISABLED"` | Yes (#21 `PATCH`, #23 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `IAMPolicy` | 8 | `CREATE` |
| `IAMServiceAccount` | 6 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 13 | `CREATE` | `GET` `404` | `.../locations/us-central1/environments/`<br>`composerenvironment-${uniqueId}` | Pre-create existence check |
| 14 | `CREATE` | `POST` `200` | `.../locations/us-central1/environments` | LRO: create -> done (#15)<br>Created resource |
| 16 | `UPDATE` | `GET` `200` | `.../locations/us-central1/environments/`<br>`composerenvironment-${uniqueId}` | Pre-update read |
| 17 | `UPDATE` | `PATCH` `200` | `.../locations/us-central1/environments/`<br>`composerenvironment-${uniqueId}` | LRO: update -> done (#18)<br>updateMask: config.softwareConfig.cloudDataLineageIntegration |
| 19 | `UPDATE` | `PATCH` `200` | `.../locations/us-central1/environments/`<br>`composerenvironment-${uniqueId}` | LRO: update -> done (#20)<br>updateMask: config.maintenanceWindow |
| 21 | `UPDATE` | `PATCH` `200` | `.../locations/us-central1/environments/`<br>`composerenvironment-${uniqueId}` | LRO: update -> done (#22)<br>updateMask: config.dataRetentionConfig.airflowMetadataRetentionConfig |
| 23 | `UPDATE` | `PATCH` `200` | `.../locations/us-central1/environments/`<br>`composerenvironment-${uniqueId}` | LRO: update -> done (#24)<br>updateMask: config.softwareConfig.webServerPluginsMode |
| 25 | `UPDATE` | `PATCH` `200` | `.../locations/us-central1/environments/`<br>`composerenvironment-${uniqueId}` | LRO: update -> done (#26)<br>updateMask: config.privateEnvironmentConfig.enablePrivateBuildsOnly |
| 27 | `UPDATE` | `PATCH` `200` | `.../locations/us-central1/environments/`<br>`composerenvironment-${uniqueId}` | LRO: update -> done (#28)<br>updateMask: config.privateEnvironmentConfig.enablePrivateEnvironment |
| 29 | `UPDATE` | `PATCH` `200` | `.../locations/us-central1/environments/`<br>`composerenvironment-${uniqueId}` | LRO: update -> done (#30)<br>updateMask: config.nodeConfig.network, config.nodeConfig.subnetwork |
| 31 | `UPDATE` | `GET` `200` | `.../locations/us-central1/environments/`<br>`composerenvironment-${uniqueId}` | Post-update read (matches `update.yaml`) |
| 32 | `DELETE` | `DELETE` `200` | `.../locations/us-central1/environments/`<br>`composerenvironment-${uniqueId}` | LRO: delete -> done (#33)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 9/9 mutated fields from `update.yaml` sent across 7 `UPDATE` mutation RPCs.
- [x] **V3 (End-State):** Final GCP response and `_generated_object_composerenvironmentdefaultsandupdaters.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
