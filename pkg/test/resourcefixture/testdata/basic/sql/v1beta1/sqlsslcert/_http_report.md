# HTTP Lifecycle Report: `sqlsslcert`

- **Primary Resource:** `SQLSSLCert` (`sql.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `sqlsslcert-${uniqueId}`
- **Source Log:** `_http.log` (14 total HTTP entries, 10 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:991596fce3ba6150`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

_No `update.yaml` in this fixture._

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `SQLInstance` | 10 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 7 | `CREATE` | `POST` `200` | `.../instances/sqlinstance-${uniqueId}/`<br>`sslCerts` | Created resource |
| 9 | `CREATE` | `GET` `200` | `.../instances/sqlinstance-${uniqueId}/sslCerts/`<br>`0000000000000000000000000000000000000000` | Post-create read (matches `create.yaml`) |
| 10 | `DELETE` | `DELETE` `200` | `.../instances/sqlinstance-${uniqueId}/sslCerts/`<br>`0000000000000000000000000000000000000000` | LRO: UPDATE -> done (#11)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** N/A (no `update.yaml` in fixture).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_sqlsslcert.golden.yaml` match `create.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
