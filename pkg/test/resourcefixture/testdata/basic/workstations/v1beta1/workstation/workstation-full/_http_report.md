# HTTP Lifecycle Report: `workstation-full`

- **Primary Resource:** `Workstation` (`workstations.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `workstation-${uniqueId}`
- **Source Log:** `_http.log` (36 total HTTP entries, 26 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:9de03b673cffae94`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.annotations` | **from:** `[{"key": "a-key1", "value": "a-value1"}]`<br>**to:** `[{"key": "a-key1", "value": "a-value1"}, {"key": "a-key2", "v...` | Yes (#19 `PATCH`) | Yes |
| `spec.displayName` | **from:** `"workstation-${uniqueId}-displayname"`<br>**to:** `"workstation-${uniqueId}-displayname-updated"` | Yes (#19 `PATCH`) | Yes |
| `spec.labels` | **from:** `[{"key": "l-key1", "value": "l-value1"}]`<br>**to:** `[{"key": "l-key1", "value": "l-value1"}, {"key": "l-key2", "v...` | Yes (#19 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `ComputeNetwork` | 9 | `CREATE`, `DELETE` |
| `ComputeSubnetwork` | 5 | `CREATE`, `DELETE` |
| `WorkstationCluster` | 6 | `CREATE`, `DELETE` |
| `WorkstationConfig` | 6 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 15 | `CREATE` | `GET` `404` | `.../locations/us-east1/workstationClusters/workstationcluster-${uniqueId}/workstationConfigs/workstationconfig-${uniqueId}/workstations/`<br>`workstation-${uniqueId}` | Pre-create existence check |
| 16 | `CREATE` | `POST` `200` | `.../locations/us-east1/workstationClusters/workstationcluster-${uniqueId}/workstationConfigs/workstationconfig-${uniqueId}/`<br>`workstations`<br>`?workstationId=workstation-${uniqueId}` | LRO: create -> done (#17)<br>Created resource |
| 18 | `UPDATE` | `GET` `200` | `.../locations/us-east1/workstationClusters/workstationcluster-${uniqueId}/workstationConfigs/workstationconfig-${uniqueId}/workstations/`<br>`workstation-${uniqueId}` | Pre-update read |
| 19 | `UPDATE` | `PATCH` `200` | `.../locations/us-east1/workstationClusters/workstationcluster-${uniqueId}/workstationConfigs/workstationconfig-${uniqueId}/workstations/`<br>`workstation-${uniqueId}` | LRO: update -> done (#20)<br>updateMask: annotations, displayName, labels |
| 21 | `DELETE` | `GET` `200` | `.../locations/us-east1/workstationClusters/workstationcluster-${uniqueId}/workstationConfigs/workstationconfig-${uniqueId}/workstations/`<br>`workstation-${uniqueId}` | Pre-delete read |
| 22 | `DELETE` | `DELETE` `200` | `.../locations/us-east1/workstationClusters/workstationcluster-${uniqueId}/workstationConfigs/workstationconfig-${uniqueId}/workstations/`<br>`workstation-${uniqueId}` | LRO: delete -> done (#23)<br>Deleted resource |
| 24 | `DELETE` | `GET` `404` | `.../locations/us-east1/workstationClusters/workstationcluster-${uniqueId}/workstationConfigs/workstationconfig-${uniqueId}/workstations/`<br>`workstation-${uniqueId}` | Post-delete 404 confirmation |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 3/3 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_workstation-full.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
