# HTTP Lifecycle Report: `cloudidsendpoint`

- **Primary Resource:** `CloudIDSEndpoint` (`cloudids.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `cloudidsendpoint-${uniqueId}`
- **Source Log:** `_http.log` (37 total HTTP entries, 28 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:b5272da91a4405b0`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.threatExceptions` | **from:** *(unset)*<br>**to:** `["123"]` | Yes (#22 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `ComputeAddress` | 9 | `CREATE`, `DELETE` |
| `ComputeNetwork` | 9 | `CREATE`, `DELETE` |
| `Project` | 5 | `CREATE`, `DELETE` |
| `ServiceNetworkingConnection` | 5 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 18 | `CREATE` | `GET` `404` | `.../locations/us-west2-a/endpoints/`<br>`cloudidsendpoint-${uniqueId}` | Pre-create existence check |
| 19 | `CREATE` | `POST` `200` | `.../locations/us-west2-a/endpoints`<br>`?endpointId=cloudidsendpoint-${uniqueId}` | LRO: create -> done (#20)<br>Created resource |
| 21 | `CREATE` | `GET` `200` | `.../locations/us-west2-a/endpoints/`<br>`cloudidsendpoint-${uniqueId}` | Post-create read (matches `create.yaml`) |
| 22 | `UPDATE` | `PATCH` `200` | `.../locations/us-west2-a/endpoints/`<br>`cloudidsendpoint-${uniqueId}` | LRO: update -> done (#23)<br>updateMask: threatExceptions |
| 24 | `UPDATE` | `GET` `200` | `.../locations/us-west2-a/endpoints/`<br>`cloudidsendpoint-${uniqueId}` | Post-update read (matches `update.yaml`) |
| 25 | `DELETE` | `DELETE` `200` | `.../locations/us-west2-a/endpoints/`<br>`cloudidsendpoint-${uniqueId}` | LRO: delete -> done (#26)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 1/1 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_cloudidsendpoint.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
