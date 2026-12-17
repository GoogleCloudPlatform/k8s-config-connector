# HTTP Lifecycle Report: `memorystoretokenauthuser-minimal`

- **Primary Resource:** `MemorystoreTokenAuthUser` (`memorystore.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `memorystoretokenauthuser-${uniqueId}`
- **Source Log:** `_http.log` (36 total HTTP entries, 30 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:2512fe45d32fadb9`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

_No `update.yaml` in this fixture._

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `ComputeNetwork` | 9 | `CREATE`, `DELETE` |
| `ComputeSubnetwork` | 5 | `CREATE`, `DELETE` |
| `MemorystoreInstance` | 6 | `CREATE`, `DELETE` |
| `NetworkConnectivityServiceConnectionPolicy` | 10 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 19 | `CREATE` | `GET` `404` | `.../locations/us-central1/instances/memorystoreinstance-${uniqueId}/tokenAuthUsers/`<br>`memorystoretokenauthuser-${uniqueId}` | Pre-create existence check |
| 20 | `CREATE` | `POST` `200` | `.../locations/us-central1/instances/`<br>`memorystoreinstance-${uniqueId}:addTokenAuthUser` | LRO: update -> done (#21)<br>Created resource |
| 22 | `CREATE` | `GET` `200` | `.../locations/us-central1/instances/memorystoreinstance-${uniqueId}/tokenAuthUsers/`<br>`memorystoretokenauthuser-${uniqueId}` | Post-create read (matches `create.yaml`) |
| 23 | `DELETE` | `DELETE` `200` | `.../locations/us-central1/instances/memorystoreinstance-${uniqueId}/tokenAuthUsers/`<br>`memorystoretokenauthuser-${uniqueId}` | LRO: delete -> done (#24)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** N/A (no `update.yaml` in fixture).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_memorystoretokenauthuser-minimal.golden.yaml` match `create.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
