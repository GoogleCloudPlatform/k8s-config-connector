# HTTP Lifecycle Report: `sqlinstance-replicationcluster-direct`

- **Primary Resource:** `SQLInstance` (`sql.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `sqlinstance-primary-direct-${uniqueId}`
- **Source Log:** `_http.log` (22 total HTTP entries, 0 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:7aba52a0ae792175`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.replicationCluster.`<br>`.failoverDrReplicaRef` | **from:** *(unset)*<br>**to:** `"sqlinstance-replica-direct-${uniqueId}"` | Yes (#14 `PUT`) | Yes |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 1 | `CREATE` | `GET` `404` | `.../instances/`<br>`sqlinstance-replica-direct-${uniqueId}` | Pre-create existence check |
| 2 | `CREATE` | `GET` `404` | `.../instances/`<br>`sqlinstance-primary-direct-${uniqueId}` | Pre-create existence check |
| 3 | `CREATE` | `POST` `200` | `.../instances` | LRO: CREATE -> done (#4)<br>Created resource |
| 5 | `CREATE` | `GET` `200` | `.../instances/`<br>`sqlinstance-primary-direct-${uniqueId}` | Post-create read (matches `create.yaml`) |
| 6 | `CREATE` | `GET` `200` | `.../instances/sqlinstance-primary-direct-${uniqueId}/`<br>`users` | Post-create read (matches `create.yaml`) |
| 7 | `CREATE` | `DELETE` `200` | `.../instances/sqlinstance-primary-direct-${uniqueId}/`<br>`users`<br>`?host=%&name=root` | LRO: DELETE_USER -> done (sync)<br>Composite create follow-up (`DELETE`) |
| 8 | `CREATE` | `GET` `404` | `.../instances/`<br>`sqlinstance-replica-direct-${uniqueId}` | Post-create eventual-consistency poll |
| 9 | `CREATE` | `POST` `200` | `.../instances` | LRO: CREATE_REPLICA -> done (#10)<br>Composite create follow-up (`POST`) |
| 11 | `CREATE` | `GET` `200` | `.../instances/`<br>`sqlinstance-replica-direct-${uniqueId}` | Post-create read (matches `create.yaml`) |
| 12 | `CREATE` | `GET` `200` | `.../instances/sqlinstance-replica-direct-${uniqueId}/`<br>`users` | Post-create read (matches `create.yaml`) |
| 13 | `UPDATE` | `GET` `200` | `.../instances/`<br>`sqlinstance-primary-direct-${uniqueId}` | Pre-update read |
| 14 | `UPDATE` | `PUT` `200` | `.../instances/`<br>`sqlinstance-primary-direct-${uniqueId}` | LRO: UPDATE -> done (#15)<br>Updated resource (`PUT`) |
| 16 | `UPDATE` | `GET` `200` | `.../instances/`<br>`sqlinstance-primary-direct-${uniqueId}` | Post-update read (matches `update.yaml`) |
| 17 | `DELETE` | `GET` `200` | `.../instances/`<br>`sqlinstance-replica-direct-${uniqueId}` | Pre-delete read |
| 18 | `DELETE` | `GET` `200` | `.../instances/`<br>`sqlinstance-primary-direct-${uniqueId}` | Pre-delete read |
| 19 | `DELETE` | `DELETE` `200` | `.../instances/`<br>`sqlinstance-primary-direct-${uniqueId}` | LRO: DELETE -> done (#22)<br>Deleted resource |
| 20 | `DELETE` | `GET` `200` | `.../instances/`<br>`sqlinstance-replica-direct-${uniqueId}` | Pre-delete read |
| 21 | `DELETE` | `DELETE` `404` | `.../instances/`<br>`sqlinstance-replica-direct-${uniqueId}` | Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created via composite create (2 mutation RPCs) and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 1/1 mutated fields from `update.yaml` sent in `UPDATE` phase (`PUT`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_sqlinstance-replicationcluster-direct.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
