# HTTP Lifecycle Report: `sqlinstance-encryptionkey-direct`

- **Primary Resource:** `SQLInstance` (`sql.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `sqlinstance-encryptionkey-direct-${uniqueId}`
- **Source Log:** `_http.log` (66 total HTTP entries, 54 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:cd87bfd100be636f`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.settings.insightsConfig.`<br>`.queryPlansPerMinute` | **from:** `20`<br>**to:** `10` | Yes (#39 `PUT`) | Yes |
| `metadata.labels.label-one` | **from:** `"value-one"`<br>**to:** `"new-value"` | Yes (#39 `PUT`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `ComputeAddress` | 9 | `CREATE`, `DELETE` |
| `ComputeNetwork` | 9 | `CREATE`, `DELETE` |
| `IAMPolicy` | 15 | `CREATE`, `DELETE` |
| `KMSCryptoKey` | 6 | `CREATE`, `DELETE` |
| `KMSKeyRing` | 4 | `CREATE`, `DELETE` |
| `Project` | 5 | `CREATE`, `DELETE` |
| `Service` | 1 | `CREATE` |
| `ServiceNetworkingConnection` | 5 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 33 | `CREATE` | `GET` `404` | `.../instances/`<br>`sqlinstance-encryptionkey-direct-${uniqueId}` | Pre-create existence check |
| 34 | `CREATE` | `POST` `200` | `.../instances` | LRO: CREATE -> done (#35)<br>Created resource |
| 36 | `CREATE` | `GET` `200` | `.../instances/`<br>`sqlinstance-encryptionkey-direct-${uniqueId}` | Post-create read (matches `create.yaml`) |
| 37 | `CREATE` | `GET` `200` | `.../instances/sqlinstance-encryptionkey-direct-${uniqueId}/`<br>`users` | Post-create read (matches `create.yaml`) |
| 38 | `UPDATE` | `GET` `200` | `.../instances/`<br>`sqlinstance-encryptionkey-direct-${uniqueId}` | Pre-update read |
| 39 | `UPDATE` | `PUT` `200` | `.../instances/`<br>`sqlinstance-encryptionkey-direct-${uniqueId}` | LRO: UPDATE -> done (#40)<br>Updated resource (`PUT`) |
| 41 | `UPDATE` | `GET` `200` | `.../instances/`<br>`sqlinstance-encryptionkey-direct-${uniqueId}` | Post-update read (matches `update.yaml`) |
| 42 | `DELETE` | `GET` `200` | `.../instances/`<br>`sqlinstance-encryptionkey-direct-${uniqueId}` | Pre-delete read |
| 43 | `DELETE` | `DELETE` `200` | `.../instances/`<br>`sqlinstance-encryptionkey-direct-${uniqueId}` | LRO: DELETE -> done (#44)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 2/2 mutated fields from `update.yaml` sent in `UPDATE` phase (`PUT`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_sqlinstance-encryptionkey-direct.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
