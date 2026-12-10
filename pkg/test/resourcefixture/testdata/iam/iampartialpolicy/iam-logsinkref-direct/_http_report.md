# HTTP Lifecycle Report: `iam-logsinkref-direct`

- **Primary Resource:** `IAMPartialPolicy` (`iam.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `iampartialpolicy-${uniqueId}`
- **Source Log:** `_http.log` (14 total HTTP entries, 14 dependency entries)
- **Validation Status:** FAIL (6/7 checks passed)
- **Integrity Hash:** `sha256:5aa0bd309a0b0590`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

_No `update.yaml` in this fixture._

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `LoggingLogSink` | 4 | `CREATE`, `DELETE` |
| `PubSubTopic` | 10 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

_No primary resource RPC entries recorded._

## 3. Automated Validation Checks

- [ ] **V1 (Create):** No creation mutation RPC (`POST`/`PUT`/`PATCH`) found for primary resource in `CREATE` phase.
  - `<hint_for_agent>`: Verify that the controller's Create() method invokes the GCP API and that the primary resource is not being skipped or filtered out.
- [x] **V2 (Update):** N/A (no `update.yaml` in fixture).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_iam-logsinkref-direct.golden.yaml` match `create.yaml`.
- [x] **V4 (Delete):** No `DELETE` RPC required (resource is non-deletable or configured with abandon deletion policy).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
