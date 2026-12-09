# HTTP Lifecycle Report: `storagebucketipfilter`

- **Primary Resource:** `StorageBucket` (`storage.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `storagebucket-sample-${uniqueId}`
- **Source Log:** `_http.log` (14 total HTTP entries, 7 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:0dc68775fa4b68d0`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.ipFilter.`<br>`.allowAllServiceAgentAccess` | **from:** `true`<br>**to:** `false` | Yes (#8 `PATCH`) | Yes |
| `spec.ipFilter.`<br>`.publicNetworkSource.`<br>`.allowedIpCidrRanges` | **from:** `["8.8.8.8/32"]`<br>**to:** `["8.8.8.8/32", "9.9.9.9/32"]` | Yes (#8 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `ComputeNetwork` | 7 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 5 | `CREATE` | `GET` `404` | `/storage/v1/b/`<br>`storagebucket-sample-${uniqueId}` | Pre-create existence check |
| 6 | `CREATE` | `POST` `200` | `/storage/v1/b?project=${projectId}` | Created resource |
| 7 | `CREATE` | `GET` `200` | `/storage/v1/b/`<br>`storagebucket-sample-${uniqueId}` | Post-create read (matches `create.yaml`) |
| 8 | `UPDATE` | `PATCH` `200` | `/storage/v1/b/`<br>`storagebucket-sample-${uniqueId}` | Updated resource (`PATCH`) |
| 9 | `UPDATE` | `GET` `200` | `/storage/v1/b/`<br>`storagebucket-sample-${uniqueId}` | Post-update read (matches `update.yaml`) |
| 10 | `DELETE` | `GET` `403` | `/storage/v1/b/storagebucket-sample-${uniqueId}/`<br>`o`<br>`?versions=true` | Pre-delete read |
| 11 | `DELETE` | `DELETE` `204` | `/storage/v1/b/`<br>`storagebucket-sample-${uniqueId}` | Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 2/2 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_storagebucketipfilter.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`204 No Content`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
