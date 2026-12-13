# HTTP Lifecycle Report: `memorystoreauthtoken-minimal`

- **Primary Resource:** `MemorystoreAuthToken` (`memorystore.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `memorystoreauthtoken-${uniqueId}`
- **Source Log:** `_http.log` (43 total HTTP entries, 39 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:9686dd62eb208ff9`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

_No `update.yaml` in this fixture._

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `ComputeNetwork` | 9 | `CREATE`, `DELETE` |
| `ComputeSubnetwork` | 5 | `CREATE`, `DELETE` |
| `MemorystoreInstance` | 8 | `CREATE`, `DELETE` |
| `MemorystoreTokenAuthUser` | 7 | `CREATE`, `DELETE` |
| `NetworkConnectivityServiceConnectionPolicy` | 10 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 25 | `CREATE` | `GET` `200` | `.../locations/us-central1/instances/memorystoreinstance-${uniqueId}/tokenAuthUsers/memorystoretokenauthuser-${uniqueId}/`<br>`authTokens` | Pre-create read |
| 26 | `CREATE` | `GET` `200` | `.../locations/us-central1/instances/memorystoreinstance-${uniqueId}/tokenAuthUsers/memorystoretokenauthuser-${uniqueId}/authTokens/`<br>`version-2` | Pre-create read |
| 27 | `DELETE` | `DELETE` `200` | `.../locations/us-central1/instances/memorystoreinstance-${uniqueId}/tokenAuthUsers/memorystoretokenauthuser-${uniqueId}/authTokens/`<br>`version-2` | LRO: delete -> done (#28)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource acquired via existing state (`GET 200 OK` in `CREATE` phase).
- [x] **V2 (Update):** N/A (no `update.yaml` in fixture).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_memorystoreauthtoken-minimal.golden.yaml` match `create.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
