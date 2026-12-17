# HTTP Lifecycle Report: `sqlinstance-finalbackup-direct`

- **Primary Resource:** `SQLInstance` (`sql.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `sqlinstance-finalbackup-direct-${uniqueId}`
- **Source Log:** `_http.log` (11 total HTTP entries, 0 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:4b502ad0f3642bfa`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.settings.finalBackupConfig.`<br>`.retentionDays` | **from:** `3`<br>**to:** `5` | Yes (#7 `PUT`) | Yes |
| `spec.settings.insightsConfig.`<br>`.enhancedQueryInsightsEnabled` | **from:** `true`<br>**to:** `false` | Yes (#7 `PUT`) | Yes |
| `spec.settings.insightsConfig.`<br>`.queryPlansPerMinute` | **from:** `5`<br>**to:** `10` | Yes (#7 `PUT`) | Yes |
| `spec.settings.insightsConfig.`<br>`.queryStringLength` | **from:** `1024`<br>**to:** `2048` | Yes (#7 `PUT`) | Yes |
| `spec.settings.insightsConfig.`<br>`.recordApplicationTags` | **from:** `false`<br>**to:** `true` | Yes (#7 `PUT`) | Yes |
| `spec.settings.insightsConfig.`<br>`.recordClientAddress` | **from:** `false`<br>**to:** `true` | Yes (#7 `PUT`) | Yes |
| `spec.settings.`<br>`.retainBackupsOnDelete` | **from:** `true`<br>**to:** `false` | Yes (#7 `PUT`) | Yes |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 1 | `CREATE` | `GET` `404` | `.../instances/`<br>`sqlinstance-finalbackup-direct-${uniqueId}` | Pre-create existence check |
| 2 | `CREATE` | `POST` `200` | `.../instances` | LRO: CREATE -> done (#3)<br>Created resource |
| 4 | `CREATE` | `GET` `200` | `.../instances/`<br>`sqlinstance-finalbackup-direct-${uniqueId}` | Post-create read (matches `create.yaml`) |
| 5 | `CREATE` | `GET` `200` | `.../instances/sqlinstance-finalbackup-direct-${uniqueId}/`<br>`users` | Post-create read (matches `create.yaml`) |
| 6 | `UPDATE` | `GET` `200` | `.../instances/`<br>`sqlinstance-finalbackup-direct-${uniqueId}` | Pre-update read |
| 7 | `UPDATE` | `PUT` `200` | `.../instances/`<br>`sqlinstance-finalbackup-direct-${uniqueId}` | LRO: UPDATE -> done (#8)<br>Updated resource (`PUT`) |
| 9 | `UPDATE` | `GET` `200` | `.../instances/`<br>`sqlinstance-finalbackup-direct-${uniqueId}` | Post-update read (matches `update.yaml`) |
| 10 | `DELETE` | `DELETE` `200` | `.../instances/`<br>`sqlinstance-finalbackup-direct-${uniqueId}` | LRO: DELETE -> done (#11)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 7/7 mutated fields from `update.yaml` sent in `UPDATE` phase (`PUT`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_sqlinstance-finalbackup-direct.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
