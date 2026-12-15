# HTTP Lifecycle Report: `bigqueryreservationstandard`

- **Primary Resource:** `BigQueryReservationReservation` (`bigqueryreservation.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `bigqueryreservationreservation-${uniqueId} (resourceID: bigqueryreservationreservation${uniqueId})`
- **Source Log:** `_http.log` (10 total HTTP entries, 4 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:6e06e2ba3e5c98f1`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.autoscale.maxSlots` | **from:** `50`<br>**to:** `100` | Yes (#6 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `BigQueryReservationReservationGroup` | 4 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 3 | `CREATE` | `GET` `404` | `.../locations/us-west2/reservations/`<br>`bigqueryreservationreservation${uniqueId}` | Pre-create existence check |
| 4 | `CREATE` | `POST` `200` | `.../locations/us-west2/reservations`<br>`?reservationId=bigqueryreservationreservation${uniqueId}` | Created resource |
| 5 | `UPDATE` | `GET` `200` | `.../locations/us-west2/reservations/`<br>`bigqueryreservationreservation${uniqueId}` | Pre-update read |
| 6 | `UPDATE` | `PATCH` `200` | `.../locations/us-west2/reservations/`<br>`bigqueryreservationreservation${uniqueId}` | updateMask: autoscale, reservationGroup |
| 7 | `DELETE` | `GET` `200` | `.../locations/us-west2/reservations/`<br>`bigqueryreservationreservation${uniqueId}` | Pre-delete read |
| 8 | `DELETE` | `DELETE` `200` | `.../locations/us-west2/reservations/`<br>`bigqueryreservationreservation${uniqueId}` | Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 1/1 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_bigqueryreservationstandard.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
