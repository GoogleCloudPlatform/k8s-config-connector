# HTTP Lifecycle Report: `managedidentitiesdomain-minimal`

- **Primary Resource:** `ManagedIdentitiesDomain` (`managedidentities.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `ad.min-${uniqueId}.com`
- **Source Log:** `_http.log` (9 total HTTP entries, 0 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:a7f34e6aa78dcc7f`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.labels.env` | **from:** `"test"`<br>**to:** `"test-updated"` | Yes (#5 `GRPC`) | Yes |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 1 | `CREATE` | `GRPC` `404` | `/google.cloud.managedidentities.v1.ManagedIdentitiesService/`<br>`GetDomain` | Pre-create existence check |
| 2 | `CREATE` | `GRPC` `200` | `/google.cloud.managedidentities.v1.ManagedIdentitiesService/`<br>`CreateMicrosoftAdDomain` | LRO: create -> done (#3)<br>Created resource |
| 4 | `UPDATE` | `GRPC` `200` | `/google.cloud.managedidentities.v1.ManagedIdentitiesService/`<br>`GetDomain` | Pre-update read |
| 5 | `UPDATE` | `GRPC` `200` | `/google.cloud.managedidentities.v1.ManagedIdentitiesService/`<br>`UpdateDomain` | LRO: update -> done (#6)<br>updateMask: labels |
| 7 | `DELETE` | `GRPC` `200` | `/google.cloud.managedidentities.v1.ManagedIdentitiesService/`<br>`GetDomain` | Pre-delete read |
| 8 | `DELETE` | `GRPC` `200` | `/google.cloud.managedidentities.v1.ManagedIdentitiesService/`<br>`DeleteDomain` | LRO: delete -> done (#9)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 1/1 mutated fields from `update.yaml` sent in `UPDATE` phase (`GRPC` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_managedidentitiesdomain-minimal.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
