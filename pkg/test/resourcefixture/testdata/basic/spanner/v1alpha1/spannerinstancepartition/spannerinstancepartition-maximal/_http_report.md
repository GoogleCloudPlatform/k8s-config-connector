# HTTP Lifecycle Report: `spannerinstancepartition-maximal`

- **Primary Resource:** `SpannerInstancePartition` (`spanner.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `spannerinstancepartition-${uniqueId}`
- **Source Log:** `_http.log` (13 total HTTP entries, 5 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:9dbd598791b1bc6a`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.displayName` | **from:** `"Instance Partition Max"`<br>**to:** `"Instance Partition Max Upd"` | Yes (#8 `PATCH`) | Yes |
| `spec.processingUnits` | **from:** `1000`<br>**to:** `2000` | Yes (#8 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `SpannerInstance` | 5 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 4 | `CREATE` | `GET` `404` | `.../instances/spannerinstance-${uniqueId}/instancePartitions/`<br>`spannerinstancepartition-${uniqueId}` | Pre-create existence check |
| 5 | `CREATE` | `POST` `200` | `.../instances/spannerinstance-${uniqueId}/`<br>`instancePartitions` | LRO: create -> done (#6)<br>Created resource |
| 7 | `UPDATE` | `GET` `200` | `.../instances/spannerinstance-${uniqueId}/instancePartitions/`<br>`spannerinstancepartition-${uniqueId}` | Pre-update read |
| 8 | `UPDATE` | `PATCH` `200` | `.../instances/spannerinstance-${uniqueId}/instancePartitions/`<br>`spannerinstancepartition-${uniqueId}` | LRO: update -> done (#9)<br>Updated resource (`PATCH`) |
| 10 | `DELETE` | `GET` `200` | `.../instances/spannerinstance-${uniqueId}/instancePartitions/`<br>`spannerinstancepartition-${uniqueId}` | Pre-delete read |
| 11 | `DELETE` | `DELETE` `200` | `.../instances/spannerinstance-${uniqueId}/instancePartitions/`<br>`spannerinstancepartition-${uniqueId}` | Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 2/2 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_spannerinstancepartition-maximal.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
