# HTTP Lifecycle Report: `bigqueryreservationassignment-moveassignment`

- **Primary Resource:** `BigQueryReservationAssignment` (`bigqueryreservation.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `bqassignment-${uniqueId}`
- **Source Log:** `_http.log` (14 total HTTP entries, 8 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:33f2bca19877834e`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.reservationRef` | **from:** `"bigqueryreservationreservation-${uniqueId}"`<br>**to:** `"bqreservation2-${uniqueId}"` | Yes (#8 `POST`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `BigQueryReservationReservation` | 8 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 5 | `CREATE` | `GET` `200` | `.../locations/us-west2/reservations/bigqueryreservationreservation${uniqueId}/`<br>`assignments` | Pre-create read |
| 6 | `CREATE` | `POST` `200` | `.../locations/us-west2/reservations/bigqueryreservationreservation${uniqueId}/`<br>`assignments`<br>`?assignmentId=bqassignment-${uniqueId}` | Created resource |
| 7 | `UPDATE` | `GET` `200` | `.../locations/us-west2/reservations/bigqueryreservationreservation${uniqueId}/`<br>`assignments` | Pre-update read |
| 8 | `UPDATE` | `POST` `200` | `.../locations/us-west2/reservations/bigqueryreservationreservation${uniqueId}/assignments/`<br>`bqassignment-${uniqueId}:move` | Updated resource (`POST`) |
| 9 | `DELETE` | `GET` `200` | `.../locations/us-west2/reservations/bqreservation2${uniqueId}/`<br>`assignments` | Pre-delete read |
| 10 | `DELETE` | `DELETE` `200` | `.../locations/us-west2/reservations/bqreservation2${uniqueId}/assignments/`<br>`bqassignment-${uniqueId}` | Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 1/1 mutated fields from `update.yaml` sent in `UPDATE` phase (`POST`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_bigqueryreservationassignment-moveassignment.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
