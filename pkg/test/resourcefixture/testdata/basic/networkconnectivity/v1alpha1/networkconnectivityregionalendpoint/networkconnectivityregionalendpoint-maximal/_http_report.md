# HTTP Lifecycle Report: `networkconnectivityregionalendpoint-maximal`

- **Primary Resource:** `NetworkConnectivityRegionalEndpoint` (`networkconnectivity.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `regionalendpoint-${uniqueId}`
- **Source Log:** `_http.log` (29 total HTTP entries, 23 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:68714ff157d90a5c`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

_No `.spec` or `.metadata.labels` differences between `create.yaml` and `update.yaml`._

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `ComputeAddress` | 9 | `CREATE`, `DELETE` |
| `ComputeNetwork` | 9 | `CREATE`, `DELETE` |
| `ComputeSubnetwork` | 5 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 15 | `CREATE` | `GET` `404` | `.../locations/us-central1/regionalEndpoints/`<br>`regionalendpoint-${uniqueId}` | Pre-create existence check |
| 16 | `CREATE` | `POST` `200` | `.../locations/us-central1/`<br>`regionalEndpoints`<br>`?regionalEndpointId=regionalendpoint-${uniqueId}` | LRO: create -> done (#17)<br>Created resource |
| 18 | `CREATE` | `GET` `200` | `.../locations/us-central1/regionalEndpoints/`<br>`regionalendpoint-${uniqueId}` | Post-create read (matches `create.yaml`) |
| 19 | `DELETE` | `DELETE` `200` | `.../locations/us-central1/regionalEndpoints/`<br>`regionalendpoint-${uniqueId}` | LRO: delete -> done (#20)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** N/A (no `.spec` or `.metadata.labels` changes between `create.yaml` and `update.yaml`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_networkconnectivityregionalendpoint-maximal.golden.yaml` match `create.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
