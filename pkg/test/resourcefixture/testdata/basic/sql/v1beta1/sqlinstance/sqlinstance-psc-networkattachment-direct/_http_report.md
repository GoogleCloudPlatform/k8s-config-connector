# HTTP Lifecycle Report: `sqlinstance-psc-networkattachment-direct`

- **Primary Resource:** `SQLInstance` (`sql.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `sqlinstance-psc-na-direct-${uniqueId}`
- **Source Log:** `_http.log` (67 total HTTP entries, 55 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:18e31b6dbb96f9bb`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.settings.ipConfiguration.`<br>`.pscConfig` | **from:** `[{"allowedConsumerProjects": ["${projectId}"], "networkAttach...`<br>**to:** `[{"allowedConsumerProjects": ["${projectId}"], "networkAttach...` | Yes (#36 `PUT`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `ComputeNetwork` | 20 | `CREATE`, `UPDATE`, `DELETE` |
| `ComputeNetworkAttachment` | 23 | `CREATE`, `UPDATE`, `DELETE` |
| `ComputeSubnetwork` | 12 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 25 | `CREATE` | `GET` `404` | `.../instances/`<br>`sqlinstance-psc-na-direct-${uniqueId}` | Pre-create existence check |
| 26 | `CREATE` | `POST` `200` | `.../instances` | LRO: CREATE -> done (#27)<br>Created resource |
| 28 | `CREATE` | `GET` `200` | `.../instances/`<br>`sqlinstance-psc-na-direct-${uniqueId}` | Post-create read (matches `create.yaml`) |
| 29 | `CREATE` | `GET` `200` | `.../instances/sqlinstance-psc-na-direct-${uniqueId}/`<br>`users` | Post-create read (matches `create.yaml`) |
| 30 | `CREATE` | `PATCH` `200` | `.../instances/`<br>`sqlinstance-psc-na-direct-${uniqueId}` | LRO: UPDATE -> done (#34)<br>Composite create follow-up (`PATCH`) |
| 35 | `CREATE` | `GET` `200` | `.../instances/`<br>`sqlinstance-psc-na-direct-${uniqueId}` | Post-create read (matches `create.yaml`) |
| 36 | `UPDATE` | `PUT` `200` | `.../instances/`<br>`sqlinstance-psc-na-direct-${uniqueId}` | LRO: UPDATE -> pending (sync)<br>Updated resource (`PUT`) |
| 47 | `UPDATE` | `GET` `200` | `.../instances/`<br>`sqlinstance-psc-na-direct-${uniqueId}` | Post-update read (matches `update.yaml`) |
| 48 | `DELETE` | `DELETE` `200` | `.../instances/`<br>`sqlinstance-psc-na-direct-${uniqueId}` | LRO: DELETE -> done (#49)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created via composite create (2 mutation RPCs) and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 1/1 mutated fields from `update.yaml` sent in `UPDATE` phase (`PUT`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_sqlinstance-psc-networkattachment-direct.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
