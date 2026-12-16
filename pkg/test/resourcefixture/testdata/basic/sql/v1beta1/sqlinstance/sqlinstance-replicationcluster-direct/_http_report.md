# HTTP Lifecycle Report: `sqlinstance-replicationcluster-direct`

- **Primary Resource:** `SQLInstance` (`sql.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `sqlinstance-primary-direct-${uniqueId}`
- **Source Log:** `_http.log` (22 total HTTP entries, 0 dependency entries)
- **Validation Status:** FAIL (5/7 checks passed)
- **Integrity Hash:** `sha256:20b7c368c337bd3c`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.replicationCluster.`<br>`.failoverDrReplicaRef` | **from:** *(unset)*<br>**to:** `"sqlinstance-replica-direct-${uniqueId}"` | No (0 Update RPCs) | No (mismatch) |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 1 | `CREATE` | `GET` `404` | `.../instances/`<br>`sqlinstance-replica-direct-${uniqueId}` | Pre-create existence check |
| 2 | `CREATE` | `POST` `200` | `.../instances` | LRO: CREATE -> done (#3)<br>Created resource |
| 4 | `CREATE` | `GET` `200` | `.../instances/`<br>`sqlinstance-replica-direct-${uniqueId}` | Post-create read (matches `create.yaml`) |
| 5 | `CREATE` | `GET` `200` | `.../instances/sqlinstance-replica-direct-${uniqueId}/`<br>`users` | Post-create read (matches `create.yaml`) |
| 6 | `CREATE` | `DELETE` `200` | `.../instances/sqlinstance-replica-direct-${uniqueId}/`<br>`users`<br>`?host=%&name=root` | LRO: DELETE_USER -> done (sync)<br>Composite create follow-up (`DELETE`) |
| 7 | `CREATE` | `GET` `404` | `.../instances/`<br>`sqlinstance-primary-direct-${uniqueId}` | Post-create eventual-consistency poll |
| 8 | `CREATE` | `POST` `200` | `.../instances` | LRO: CREATE -> done (#9)<br>Composite create follow-up (`POST`) |
| 10 | `CREATE` | `GET` `200` | `.../instances/`<br>`sqlinstance-primary-direct-${uniqueId}` | Post-create read (matches `create.yaml`) |
| 11 | `CREATE` | `GET` `200` | `.../instances/sqlinstance-primary-direct-${uniqueId}/`<br>`users` | Post-create read (matches `create.yaml`) |
| 12 | `CREATE` | `DELETE` `200` | `.../instances/sqlinstance-primary-direct-${uniqueId}/`<br>`users`<br>`?host=%&name=root` | LRO: DELETE_USER -> done (sync)<br>Composite create follow-up (`DELETE`) |
| 13 | `UPDATE` | `GET` `200` | `.../instances/`<br>`sqlinstance-primary-direct-${uniqueId}` | Pre-update read |
| 14 | `UPDATE` | `PUT` `400` | `.../instances/`<br>`sqlinstance-primary-direct-${uniqueId}` | Updated resource (`PUT`) |
| 15 | `UPDATE` | `GET` `200` | `.../instances/`<br>`sqlinstance-primary-direct-${uniqueId}` | Post-update read (matches `update.yaml`) |
| 16 | `UPDATE` | `PUT` `400` | `.../instances/`<br>`sqlinstance-primary-direct-${uniqueId}` | Updated resource (`PUT`) |
| 17 | `DELETE` | `GET` `200` | `.../instances/`<br>`sqlinstance-primary-direct-${uniqueId}` | Pre-delete read |
| 18 | `DELETE` | `DELETE` `200` | `.../instances/`<br>`sqlinstance-primary-direct-${uniqueId}` | LRO: DELETE -> done (#19)<br>Deleted resource |
| 20 | `DELETE` | `GET` `200` | `.../instances/`<br>`sqlinstance-replica-direct-${uniqueId}` | Pre-delete read |
| 21 | `DELETE` | `DELETE` `200` | `.../instances/`<br>`sqlinstance-replica-direct-${uniqueId}` | LRO: DELETE -> done (#22)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created via composite create (2 mutation RPCs) and post-create state matches `create.yaml`.
- [ ] **V2 (Update):** 0 mutation RPCs occurred in `UPDATE` phase despite 1 modified field(s) in `update.yaml` (spec.replicationCluster.failoverDrReplicaRef).
  - `<hint_for_agent>`: SILENT UPDATE NO-OP DETECTED: `update.yaml` modified spec.replicationCluster.failoverDrReplicaRef, but the controller made zero mutation RPCs (`PATCH`/`PUT`/`POST`) during the UPDATE phase. Check the controller's Update() diff detection and updateMask construction.
- [ ] **V3 (End-State):** 0/1 updated fields verified in final GCP state; mismatch on: `spec.replicationCluster.failoverDrReplicaRef`.
  - `<hint_for_agent>`: END-STATE MISMATCH: After the UPDATE phase, the final GCP resource state did not reflect the updated value for `spec.replicationCluster.failoverDrReplicaRef`. Check if the GCP API ignored the field (e.g. missing from updateMask) or if MockGCP/RealGCP response normalization stripped it.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
