# HTTP Lifecycle Report: `networkconnectivitygroup-maximal`

- **Primary Resource:** `NetworkConnectivityGroup` (`networkconnectivity.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `networkconnectivitygroup-maximal-${uniqueId} (resourceID: default)`
- **Source Log:** `_http.log` (15 total HTTP entries, 8 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:2216a065c09debf9`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.autoAccept.`<br>`.autoAcceptProjects` | **from:** `["${projectId}"]`<br>**to:** `["${projectId}", "project-two-${uniqueId}"]` | Yes (#9 `GRPC`) | Yes |
| `spec.description` | **from:** `"Maximal group description"`<br>**to:** `"Updated maximal group description"` | Yes (#9 `GRPC`) | Yes |
| `spec.labels.env` | **from:** `"test"`<br>**to:** `"staging"` | Yes (#9 `GRPC`) | Yes |
| `spec.labels.tier` | **from:** `"one"`<br>**to:** `"two"` | Yes (#9 `GRPC`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `NetworkConnectivityHub` | 8 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 5 | `CREATE` | `GRPC` `200` | `/google.cloud.networkconnectivity.v1.HubService/`<br>`GetGroup` | Pre-create read |
| 6 | `CREATE` | `GRPC` `200` | `/google.cloud.networkconnectivity.v1.HubService/`<br>`UpdateGroup` | LRO: update -> done (#7)<br>Created resource |
| 8 | `UPDATE` | `GRPC` `200` | `/google.cloud.networkconnectivity.v1.HubService/`<br>`GetGroup` | Pre-update read |
| 9 | `UPDATE` | `GRPC` `200` | `/google.cloud.networkconnectivity.v1.HubService/`<br>`UpdateGroup` | LRO: update -> done (#10)<br>updateMask: autoAccept.autoAcceptProjects, description, labels |
| 11 | `DELETE` | `GRPC` `200` | `/google.cloud.networkconnectivity.v1.HubService/`<br>`GetGroup` | Pre-delete read |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 4/4 mutated fields from `update.yaml` sent in `UPDATE` phase (`GRPC` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_networkconnectivitygroup-maximal.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** No `DELETE` RPC required (resource is non-deletable or configured with abandon deletion policy).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
