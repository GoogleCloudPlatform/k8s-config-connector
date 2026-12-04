# HTTP Lifecycle Report: `composerenvironmentpartialworkloads`

- **Primary Resource:** `ComposerEnvironment` (`composer.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `composerenvironment-${uniqueId}`
- **Source Log:** `_http.log` (38 total HTTP entries, 27 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:db426e64fd18154b`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.config.nodeConfig.`<br>`.composerNetworkAttachmentRef` | **from:** *(unset)*<br>**to:** `"attachment-${uniqueId}"` | Yes (#29 `PATCH`) | Yes |
| `spec.config.workloadsConfig.`<br>`.scheduler.count` | **from:** *(unset)*<br>**to:** `3` | Yes (#27 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `ComputeNetworkAttachment` | 7 | `CREATE`, `DELETE` |
| `IAMPolicy` | 8 | `CREATE` |
| `IAMServiceAccount` | 12 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 23 | `CREATE` | `GET` `404` | `.../locations/us-central1/environments/`<br>`composerenvironment-${uniqueId}` | Pre-create existence check |
| 24 | `CREATE` | `POST` `200` | `.../locations/us-central1/environments` | LRO: create -> done (#25)<br>Created resource |
| 26 | `UPDATE` | `GET` `200` | `.../locations/us-central1/environments/`<br>`composerenvironment-${uniqueId}` | Pre-update read |
| 27 | `UPDATE` | `PATCH` `200` | `.../locations/us-central1/environments/`<br>`composerenvironment-${uniqueId}` | LRO: update -> done (#28)<br>updateMask: config.workloadsConfig |
| 29 | `UPDATE` | `PATCH` `200` | `.../locations/us-central1/environments/`<br>`composerenvironment-${uniqueId}` | LRO: update -> done (#30)<br>updateMask: config.nodeConfig.composerNetworkAttachment |
| 31 | `DELETE` | `GET` `200` | `.../locations/us-central1/environments/`<br>`composerenvironment-${uniqueId}` | Pre-delete read |
| 32 | `DELETE` | `DELETE` `200` | `.../locations/us-central1/environments/`<br>`composerenvironment-${uniqueId}` | LRO: delete -> done (#33)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 2/2 mutated fields from `update.yaml` sent across 2 `UPDATE` mutation RPCs.
- [x] **V3 (End-State):** Final GCP response and `_generated_object_composerenvironmentpartialworkloads.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
