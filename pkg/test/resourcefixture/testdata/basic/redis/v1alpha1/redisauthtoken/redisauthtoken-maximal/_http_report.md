# HTTP Lifecycle Report: `redisauthtoken-maximal`

- **Primary Resource:** `RedisAuthToken` (`redis.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `redisauthtoken-${uniqueId}`
- **Source Log:** `_http.log` (46 total HTTP entries, 39 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:9a39f51d6faba679`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

_No `update.yaml` in this fixture._

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `ComputeNetwork` | 9 | `CREATE`, `DELETE` |
| `ComputeSubnetwork` | 5 | `CREATE`, `DELETE` |
| `NetworkConnectivityServiceConnectionPolicy` | 10 | `CREATE`, `DELETE` |
| `RedisCluster` | 8 | `CREATE`, `DELETE` |
| `RedisTokenAuthUser` | 7 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 23 | `CREATE` | `GET` `200` | `.../locations/us-central1/clusters/rediscluster-${uniqueId}/tokenAuthUsers/redistokenauthuser-${uniqueId}/authTokens/`<br>`version-1` | Pre-create read |
| 24 | `CREATE` | `GET` `200` | `.../locations/us-central1/clusters/rediscluster-${uniqueId}/tokenAuthUsers/redistokenauthuser-${uniqueId}/`<br>`authTokens` | Pre-create read |
| 27 | `CREATE` | `GET` `200` | `.../locations/us-central1/clusters/rediscluster-${uniqueId}/tokenAuthUsers/redistokenauthuser-${uniqueId}/`<br>`authTokens` | Pre-create read |
| 28 | `DELETE` | `GET` `200` | `.../locations/us-central1/clusters/rediscluster-${uniqueId}/tokenAuthUsers/redistokenauthuser-${uniqueId}/authTokens/`<br>`version-2` | Pre-delete read |
| 29 | `DELETE` | `DELETE` `200` | `.../locations/us-central1/clusters/rediscluster-${uniqueId}/tokenAuthUsers/redistokenauthuser-${uniqueId}/authTokens/`<br>`version-2` | LRO: delete -> done (#30)<br>Deleted resource |
| 31 | `DELETE` | `GET` `200` | `.../locations/us-central1/clusters/rediscluster-${uniqueId}/tokenAuthUsers/redistokenauthuser-${uniqueId}/authTokens/`<br>`version-1` | Pre-delete read |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource acquired via existing state (`GET 200 OK` in `CREATE` phase).
- [x] **V2 (Update):** N/A (no `update.yaml` in fixture).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_redisauthtoken-maximal.golden.yaml` match `create.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
