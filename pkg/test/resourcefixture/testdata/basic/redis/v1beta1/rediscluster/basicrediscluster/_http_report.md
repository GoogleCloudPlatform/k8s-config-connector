# HTTP Lifecycle Report: `basicrediscluster`

- **Primary Resource:** `RedisCluster` (`redis.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `rediscluster-${uniqueId}`
- **Source Log:** `_http.log` (33 total HTTP entries, 24 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:1a9f5950dd335e73`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.shardCount` | **from:** `3`<br>**to:** `10` | Yes (#20 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `ComputeNetwork` | 9 | `CREATE`, `DELETE` |
| `ComputeSubnetwork` | 5 | `CREATE`, `DELETE` |
| `NetworkConnectivityServiceConnectionPolicy` | 10 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 16 | `CREATE` | `GET` `404` | `.../locations/us-central1/clusters/`<br>`rediscluster-${uniqueId}` | Pre-create existence check |
| 17 | `CREATE` | `POST` `200` | `.../locations/us-central1/clusters`<br>`?clusterId=rediscluster-${uniqueId}` | LRO: create -> done (#18)<br>Created resource |
| 19 | `UPDATE` | `GET` `200` | `.../locations/us-central1/clusters/`<br>`rediscluster-${uniqueId}` | Pre-update read |
| 20 | `UPDATE` | `PATCH` `200` | `.../locations/us-central1/clusters/`<br>`rediscluster-${uniqueId}` | LRO: update -> done (#21)<br>updateMask: shardCount |
| 22 | `DELETE` | `GET` `200` | `.../locations/us-central1/clusters/`<br>`rediscluster-${uniqueId}` | Pre-delete read |
| 23 | `DELETE` | `DELETE` `200` | `.../locations/us-central1/clusters/`<br>`rediscluster-${uniqueId}` | LRO: delete -> done (#24)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 1/1 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_basicrediscluster.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
