# HTTP Lifecycle Report: `sqlinstance-replicationcluster-direct`

- **Primary Resource:** `SQLInstance` (`sql.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `sqlinstance-primary-direct-${uniqueId}`
- **Source Log:** `_http.log` (21 total HTTP entries, 0 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:0bc80b34cfd0ed5a`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.replicationCluster.`<br>`.failoverDrReplicaRef` | **from:** *(unset)*<br>**to:** `"sqlinstance-replica-direct-${uniqueId}"` | Yes (#14 `PUT`) | Yes |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 1 | `CREATE` | `GET` `404` | `.../instances/`<br>`sqlinstance-replica-direct-${uniqueId}` | Pre-create existence check |
| 2 | `CREATE` | `POST` `200` | `.../instances` | LRO: CREATE -> done (#3)<br>Created resource |
| 4 | `CREATE` | `GET` `200` | `.../instances/`<br>`sqlinstance-replica-direct-${uniqueId}` | Post-create read (matches `create.yaml`) |
| 5 | `CREATE` | `GET` `200` | `.../instances/sqlinstance-replica-direct-${uniqueId}/`<br>`users` | Post-create read (matches `create.yaml`) |
| 6 | `CREATE` | `DELETE` `200` | `.../instances/sqlinstance-replica-direct-${uniqueId}/`<br>`users`<br>`?host=%&name=root` | LRO: DELETE_USER -> done (sync)<br>Composite create follow-up (`DELETE`) |
| 7 | `CREATE` | `GET` `404` | `.../instances/`<br>`sqlinstance-primary-direct-${uniqueId}` | Post-create eventual-consistency poll |
| 8 | `UPDATE` | `POST` `200` | `.../instances` | LRO: CREATE -> done (#9)<br>Updated resource (`POST`) |
| 10 | `UPDATE` | `GET` `200` | `.../instances/`<br>`sqlinstance-primary-direct-${uniqueId}` | Post-update read (matches `update.yaml`) |
| 11 | `UPDATE` | `GET` `200` | `.../instances/sqlinstance-primary-direct-${uniqueId}/`<br>`users` | Post-update read (matches `update.yaml`) |
| 12 | `UPDATE` | `DELETE` `200` | `.../instances/sqlinstance-primary-direct-${uniqueId}/`<br>`users`<br>`?host=%&name=root` | LRO: DELETE_USER -> done (sync)<br>Updated resource (`DELETE`) |
| 13 | `UPDATE` | `GET` `200` | `.../instances/`<br>`sqlinstance-primary-direct-${uniqueId}` | Post-update read (matches `update.yaml`) |
| 14 | `UPDATE` | `PUT` `200` | `.../instances/`<br>`sqlinstance-primary-direct-${uniqueId}` | LRO: UPDATE -> done (#15)<br>Updated resource (`PUT`) |
| 16 | `UPDATE` | `GET` `200` | `.../instances/`<br>`sqlinstance-primary-direct-${uniqueId}` | Post-update read (matches `update.yaml`) |
| 17 | `DELETE` | `DELETE` `200` | `.../instances/`<br>`sqlinstance-primary-direct-${uniqueId}` | LRO: DELETE -> done (#18)<br>Deleted resource |
| 19 | `DELETE` | `GET` `200` | `.../instances/`<br>`sqlinstance-replica-direct-${uniqueId}` | Pre-delete read |
| 20 | `DELETE` | `DELETE` `200` | `.../instances/`<br>`sqlinstance-replica-direct-${uniqueId}` | LRO: DELETE -> done (#21)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 1/1 mutated fields from `update.yaml` sent across 2 `UPDATE` mutation RPCs.
- [x] **V3 (End-State):** Final GCP response and `_generated_object_sqlinstance-replicationcluster-direct.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
