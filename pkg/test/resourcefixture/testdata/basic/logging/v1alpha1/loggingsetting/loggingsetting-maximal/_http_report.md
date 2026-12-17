# HTTP Lifecycle Report: `loggingsetting-maximal`

- **Primary Resource:** `LoggingSetting` (`logging.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `loggingsetting-max-${uniqueId}`
- **Source Log:** `_http.log` (1 total HTTP entries, 0 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:225ac929108f3613`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

_No `update.yaml` in this fixture._

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 1 | `CREATE` | `GET` `200` | `.../settings` | Pre-create read |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource acquired via existing state (`GET 200 OK` in `CREATE` phase).
- [x] **V2 (Update):** N/A (no `update.yaml` in fixture).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_loggingsetting-maximal.golden.yaml` match `create.yaml`.
- [x] **V4 (Delete):** No `DELETE` RPC required (resource is non-deletable or configured with abandon deletion policy).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
