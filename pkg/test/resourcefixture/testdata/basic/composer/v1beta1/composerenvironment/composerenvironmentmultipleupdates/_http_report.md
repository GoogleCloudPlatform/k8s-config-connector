# HTTP Lifecycle Report: `composerenvironmentmultipleupdates`

- **Primary Resource:** `ComposerEnvironment` (`composer.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `composerenvironment-${uniqueId}`
- **Source Log:** `_http.log` (34 total HTTP entries, 21 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:e2c12c098b8f9cf8`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.config.recoveryConfig.`<br>`.scheduledSnapshotsConfig.`<br>`.enabled` | **from:** *(unset)*<br>**to:** `true` | Yes (#23 `PATCH`) | Yes |
| `spec.config.recoveryConfig.`<br>`.scheduledSnapshotsConfig.`<br>`.snapshotCreationSchedule` | **from:** *(unset)*<br>**to:** `"0 5 * * *"` | Yes (#23 `PATCH`) | Yes |
| `spec.config.recoveryConfig.`<br>`.scheduledSnapshotsConfig.`<br>`.snapshotLocation` | **from:** *(unset)*<br>**to:** `"gs://bucket-${uniqueId}/snapshots"` | Yes (#23 `PATCH`) | Yes |
| `spec.config.recoveryConfig.`<br>`.scheduledSnapshotsConfig.`<br>`.timeZone` | **from:** *(unset)*<br>**to:** `"UTC"` | Yes (#21 `PATCH`, #23 `PATCH`, #25 `PATCH`) | Yes |
| `spec.config.resilienceMode` | **from:** `"RESILIENCE_MODE_UNSPECIFIED"`<br>**to:** `"HIGH_RESILIENCE"` | Yes (#21 `PATCH`, #25 `PATCH`) | Yes |
| `spec.config.workloadsConfig.`<br>`.dagProcessor.count` | **from:** `1`<br>**to:** `2` | Yes (#21 `PATCH`, #23 `PATCH`) | Yes |
| `spec.config.workloadsConfig.`<br>`.dagProcessor.cpu` | **from:** `"0.5"`<br>**to:** `"1"` | Yes (#21 `PATCH`, #25 `PATCH`) | Yes |
| `spec.config.workloadsConfig.`<br>`.dagProcessor.memoryGB` | **from:** `"2"`<br>**to:** `"4"` | Yes (#21 `PATCH`) | Yes |
| `spec.config.workloadsConfig.`<br>`.dagProcessor.storageGB` | **from:** `"1"`<br>**to:** `"2"` | Yes (#21 `PATCH`) | Yes |
| `spec.config.workloadsConfig.`<br>`.scheduler.count` | **from:** `1`<br>**to:** `2` | Yes (#21 `PATCH`, #23 `PATCH`) | Yes |
| `spec.config.workloadsConfig.`<br>`.scheduler.cpu` | **from:** `"0.5"`<br>**to:** `"1"` | Yes (#21 `PATCH`, #25 `PATCH`) | Yes |
| `spec.config.workloadsConfig.`<br>`.scheduler.memoryGB` | **from:** `"2"`<br>**to:** `"2.5"` | Yes (#21 `PATCH`) | Yes |
| `spec.config.workloadsConfig.`<br>`.scheduler.storageGB` | **from:** `"1"`<br>**to:** `"2"` | Yes (#21 `PATCH`) | Yes |
| `spec.config.workloadsConfig.`<br>`.triggerer.count` | **from:** `1`<br>**to:** `2` | Yes (#21 `PATCH`, #23 `PATCH`) | Yes |
| `spec.config.workloadsConfig.`<br>`.triggerer.cpu` | **from:** `"0.5"`<br>**to:** `"1"` | Yes (#21 `PATCH`, #25 `PATCH`) | Yes |
| `spec.config.workloadsConfig.`<br>`.triggerer.memoryGB` | **from:** `"1"`<br>**to:** `"1.5"` | Yes (#21 `PATCH`) | Yes |
| `spec.config.workloadsConfig.`<br>`.webServer.cpu` | **from:** `"0.5"`<br>**to:** `"1"` | Yes (#21 `PATCH`, #25 `PATCH`) | Yes |
| `spec.config.workloadsConfig.`<br>`.webServer.memoryGB` | **from:** `"2"`<br>**to:** `"3"` | Yes (#21 `PATCH`) | Yes |
| `spec.config.workloadsConfig.`<br>`.webServer.storageGB` | **from:** `"1"`<br>**to:** `"2"` | Yes (#21 `PATCH`) | Yes |
| `spec.config.workloadsConfig.`<br>`.worker.cpu` | **from:** `"0.5"`<br>**to:** `"1"` | Yes (#21 `PATCH`, #25 `PATCH`) | Yes |
| `spec.config.workloadsConfig.`<br>`.worker.maxCount` | **from:** `3`<br>**to:** `6` | Yes (#21 `PATCH`, #23 `PATCH`) | Yes |
| `spec.config.workloadsConfig.`<br>`.worker.memoryGB` | **from:** `"2"`<br>**to:** `"2.5"` | Yes (#21 `PATCH`) | Yes |
| `spec.config.workloadsConfig.`<br>`.worker.minCount` | **from:** `1`<br>**to:** `2` | Yes (#21 `PATCH`, #23 `PATCH`) | Yes |
| `spec.config.workloadsConfig.`<br>`.worker.storageGB` | **from:** `"1"`<br>**to:** `"2"` | Yes (#21 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `IAMPolicy` | 8 | `CREATE` |
| `IAMServiceAccount` | 7 | `CREATE`, `DELETE` |
| `StorageBucket` | 6 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 17 | `CREATE` | `GET` `404` | `.../locations/us-central1/environments/`<br>`composerenvironment-${uniqueId}` | Pre-create existence check |
| 18 | `CREATE` | `POST` `200` | `.../locations/us-central1/environments` | LRO: create -> done (#19)<br>Created resource |
| 20 | `UPDATE` | `GET` `200` | `.../locations/us-central1/environments/`<br>`composerenvironment-${uniqueId}` | Pre-update read |
| 21 | `UPDATE` | `PATCH` `200` | `.../locations/us-central1/environments/`<br>`composerenvironment-${uniqueId}` | LRO: update -> done (#22)<br>updateMask: config.workloadsConfig |
| 23 | `UPDATE` | `PATCH` `200` | `.../locations/us-central1/environments/`<br>`composerenvironment-${uniqueId}` | LRO: update -> done (#24)<br>updateMask: config.recoveryConfig.scheduledSnapshotsConfig |
| 25 | `UPDATE` | `PATCH` `200` | `.../locations/us-central1/environments/`<br>`composerenvironment-${uniqueId}` | LRO: update -> done (#26)<br>updateMask: config.resilienceMode |
| 27 | `DELETE` | `GET` `200` | `.../locations/us-central1/environments/`<br>`composerenvironment-${uniqueId}` | Pre-delete read |
| 28 | `DELETE` | `DELETE` `200` | `.../locations/us-central1/environments/`<br>`composerenvironment-${uniqueId}` | LRO: delete -> done (#29)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 24/24 mutated fields from `update.yaml` sent across 3 `UPDATE` mutation RPCs.
- [x] **V3 (End-State):** Final GCP response and `_generated_object_composerenvironmentmultipleupdates.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
