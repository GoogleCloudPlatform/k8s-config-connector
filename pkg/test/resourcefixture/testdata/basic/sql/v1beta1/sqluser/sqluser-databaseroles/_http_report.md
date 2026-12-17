# HTTP Lifecycle Report: `sqluser-databaseroles`

- **Primary Resource:** `SQLUser` (`sql.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `sqluser-${uniqueId}`
- **Source Log:** `_http.log` (27 total HTTP entries, 13 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:413c9ea42d5f7237`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.databaseRoles` | **from:** `["cloudsqlsuperuser"]`<br>**to:** `["cloudsqlsuperuser", "pg_monitor"]` | Yes (#17 `PUT`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `SQLInstance` | 13 | `CREATE`, `UPDATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 5 | `CREATE` | `GET` `200` | `.../instances/sqlinstance-${uniqueId}/`<br>`users` | Pre-create read |
| 7 | `CREATE` | `POST` `200` | `.../instances/sqlinstance-${uniqueId}/`<br>`users` | LRO: CREATE_USER -> done (sync)<br>Created resource |
| 8 | `CREATE` | `GET` `200` | `.../instances/sqlinstance-${uniqueId}/`<br>`users` | Post-create read (matches `create.yaml`) |
| 10 | `CREATE` | `GET` `200` | `.../instances/sqlinstance-${uniqueId}/users/`<br>`sqluser-${uniqueId}` | Post-create read (matches `create.yaml`) |
| 11 | `CREATE` | `GET` `200` | `.../instances/sqlinstance-${uniqueId}/`<br>`users` | Post-create read (matches `create.yaml`) |
| 13 | `CREATE` | `GET` `200` | `.../instances/sqlinstance-${uniqueId}/users/`<br>`sqluser-${uniqueId}` | Post-create read (matches `create.yaml`) |
| 14 | `UPDATE` | `GET` `200` | `.../instances/sqlinstance-${uniqueId}/`<br>`users` | Pre-update read |
| 16 | `UPDATE` | `GET` `200` | `.../instances/sqlinstance-${uniqueId}/users/`<br>`sqluser-${uniqueId}` | Pre-update read |
| 17 | `UPDATE` | `PUT` `200` | `.../instances/sqlinstance-${uniqueId}/`<br>`users`<br>`?databaseRoles=cloudsqlsuperuser&databaseRoles=pg_monitor&host=&name=sqluser-${uniqueId}&revokeExistingRoles=true` | LRO: UPDATE_USER -> done (sync)<br>Updated resource (`PUT`) |
| 18 | `UPDATE` | `GET` `200` | `.../instances/sqlinstance-${uniqueId}/`<br>`users` | Post-update read (matches `update.yaml`) |
| 20 | `UPDATE` | `GET` `200` | `.../instances/sqlinstance-${uniqueId}/users/`<br>`sqluser-${uniqueId}` | Post-update read (matches `update.yaml`) |
| 21 | `DELETE` | `GET` `200` | `.../instances/sqlinstance-${uniqueId}/`<br>`users` | Pre-delete read |
| 23 | `DELETE` | `GET` `200` | `.../instances/sqlinstance-${uniqueId}/users/`<br>`sqluser-${uniqueId}` | Pre-delete read |
| 24 | `DELETE` | `DELETE` `200` | `.../instances/sqlinstance-${uniqueId}/`<br>`users`<br>`?host=&name=sqluser-${uniqueId}` | LRO: DELETE_USER -> done (sync)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 1/1 mutated fields from `update.yaml` sent in `UPDATE` phase (`PUT`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_sqluser-databaseroles.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
