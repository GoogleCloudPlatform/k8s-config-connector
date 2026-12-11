# HTTP Lifecycle Report: `managedidentitiesdomain-maximal`

- **Primary Resource:** `ManagedIdentitiesDomain` (`managedidentities.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `ad.max-${uniqueId}.com`
- **Source Log:** `_http.log` (18 total HTTP entries, 9 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:49226cf7c72b488f`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.labels.env` | **from:** `"test"`<br>**to:** `"updated"` | Yes (#10 `GRPC`) | Yes |
| `spec.labels.extra` | **from:** *(unset)*<br>**to:** `"label"` | Yes (#10 `GRPC`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `ComputeNetwork` | 9 | `CREATE`, `UPDATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 5 | `CREATE` | `GRPC` `404` | `/google.cloud.managedidentities.v1.ManagedIdentitiesService/`<br>`GetDomain` | Pre-create existence check |
| 6 | `CREATE` | `GRPC` `200` | `/google.cloud.managedidentities.v1.ManagedIdentitiesService/`<br>`CreateMicrosoftAdDomain` | LRO: create -> done (#8)<br>Created resource |
| 9 | `UPDATE` | `GRPC` `200` | `/google.cloud.managedidentities.v1.ManagedIdentitiesService/`<br>`GetDomain` | Pre-update read |
| 10 | `UPDATE` | `GRPC` `200` | `/google.cloud.managedidentities.v1.ManagedIdentitiesService/`<br>`UpdateDomain` | LRO: update -> done (#12)<br>updateMask: labels |
| 13 | `DELETE` | `GRPC` `200` | `/google.cloud.managedidentities.v1.ManagedIdentitiesService/`<br>`GetDomain` | Pre-delete read |
| 14 | `DELETE` | `GRPC` `200` | `/google.cloud.managedidentities.v1.ManagedIdentitiesService/`<br>`DeleteDomain` | LRO: delete -> done (#15)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 2/2 mutated fields from `update.yaml` sent in `UPDATE` phase (`GRPC` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_managedidentitiesdomain-maximal.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
